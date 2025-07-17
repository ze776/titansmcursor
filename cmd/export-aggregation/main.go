package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"ezline/internal/config"
	"ezline/internal/db"
	"ezline/internal/logger"
	"ezline/internal/models"
	"ezline/internal/service"
)

func main() {
	// Парсинг аргументов командной строки
	var documentID string
	flag.StringVar(&documentID, "document-id", "", "ID документа для экспорта (обязательный)")
	flag.Parse()

	if documentID == "" {
		fmt.Println("Ошибка: не указан ID документа")
		fmt.Println("Использование: go run cmd/export-aggregation/main.go --document-id=<UUID>")
		fmt.Println("Пример: go run cmd/export-aggregation/main.go --document-id=6c58e3d1-46bc-11f0-a20f-e9dbffb879f4")
		os.Exit(1)
	}

	// Загрузка конфигурации
	cfg, err := config.LoadConfig("config.json")
	if err != nil {
		log.Fatalf("Ошибка загрузки конфигурации: %v", err)
	}

	// Инициализация логгера
	logger := logger.New(cfg.LogLevel, os.Stdout)
	logger.Infof("=== Утилита экспорта агрегации ===")
	logger.Infof("Восстанавливаю OUT_AGGREGATION файлы для документа: %s", documentID)

	// Подключение к БД
	database, err := db.Connect(filepath.Join(cfg.DataDir, "ezline.db"))
	if err != nil {
		log.Fatalf("Ошибка подключения к БД: %v", err)
	}
	defer database.Close()

	// Инициализация FileManager
	fileManager := service.NewFileManager(
		cfg.IncomingDir,
		cfg.OutgoingDir,
		cfg.ArchiveDir,
		cfg.LineID,
		logger,
	)

	// 1. Поиск задачи агрегации по document_id
	logger.Infof("Поиск задачи агрегации по document_id: %s", documentID)
	task, err := database.GetLegacyAggregationTaskByID(documentID)
	if err != nil {
		log.Fatalf("Ошибка получения задачи агрегации: %v", err)
	}

	logger.Infof("Найдена задача агрегации:")
	logger.Infof("  ID: %s", task.ID)
	logger.Infof("  Document ID: %s", task.DocumentID)
	logger.Infof("  Статус: %s", task.Status)
	logger.Infof("  Уровень агрегации: %s", task.Level)
	logger.Infof("  Режим: %s", task.Mode)
	logger.Infof("  L00 всего: %d, L01 всего: %d, L02 всего: %d", task.L00All, task.L01All, task.L02All)

	// 2. Получение всех кодов агрегации для задачи
	logger.Infof("Получение кодов агрегации для задачи: %s", task.ID)
	allCodes, err := database.GetAggregationCodesByTaskID(task.ID)
	if err != nil {
		log.Fatalf("Ошибка получения кодов агрегации: %v", err)
	}

	logger.Infof("Получено кодов агрегации: %d", len(allCodes))

	// 3. Группировка кодов по уровням и создание структуры для экспорта
	l01Aggregates, l02Aggregates, err := buildAggregationStructure(allCodes, logger)
	if err != nil {
		log.Fatalf("Ошибка построения структуры агрегации: %v", err)
	}

	logger.Infof("Структура агрегации:")
	logger.Infof("  Агрегатов L01 (коробки): %d", len(l01Aggregates))
	logger.Infof("  Агрегатов L02 (паллеты): %d", len(l02Aggregates))

	// 4. Генерация файлов результатов
	logger.Infof("Генерация файлов результатов агрегации...")
	resultFiles, err := fileManager.GenerateAggregationResultFiles(task, l01Aggregates, l02Aggregates)
	if err != nil {
		log.Fatalf("Ошибка генерации файлов результатов: %v", err)
	}

	// 5. Вывод результатов
	fmt.Println("\n=== РЕЗУЛЬТАТ ЭКСПОРТА ===")
	fmt.Printf("Документ: %s\n", documentID)
	fmt.Printf("Статус задачи: %s\n", task.Status)
	fmt.Printf("Уровень агрегации: %s\n", task.Level)
	fmt.Printf("Создано файлов: %d\n", len(resultFiles))

	for _, filePath := range resultFiles {
		fileName := filepath.Base(filePath)
		fmt.Printf("  ✅ %s\n", fileName)
	}

	// 6. Дополнительная статистика
	fmt.Println("\n=== СТАТИСТИКА ===")

	// Подсчет кодов по уровням
	l00Count := 0
	l01Count := 0
	l02Count := 0
	l00Used := 0
	l01Used := 0
	l02Used := 0

	for _, code := range allCodes {
		switch code.Level {
		case models.CodeLevelL00:
			l00Count++
			if code.Status == models.AggregationCodeStatusUsed {
				l00Used++
			}
		case models.CodeLevelL01:
			l01Count++
			if code.Status == models.AggregationCodeStatusUsed {
				l01Used++
			}
		case models.CodeLevelL02:
			l02Count++
			if code.Status == models.AggregationCodeStatusUsed {
				l02Used++
			}
		}
	}

	fmt.Printf("Коды L00 (товары): %d всего, %d использовано\n", l00Count, l00Used)
	fmt.Printf("Коды L01 (коробки): %d всего, %d использовано\n", l01Count, l01Used)
	fmt.Printf("Коды L02 (паллеты): %d всего, %d использовано\n", l02Count, l02Used)

	// 7. Детализация по агрегатам
	if len(l01Aggregates) > 0 {
		fmt.Println("\n=== ДЕТАЛИЗАЦИЯ L01 (первые 5) ===")
		count := 0
		for l01Code, l00Codes := range l01Aggregates {
			if count >= 5 {
				break
			}
			fmt.Printf("L01 %s: %d кодов L00\n", l01Code, len(l00Codes))
			count++
		}
		if len(l01Aggregates) > 5 {
			fmt.Printf("... и еще %d агрегатов L01\n", len(l01Aggregates)-5)
		}
	}

	if len(l02Aggregates) > 0 {
		fmt.Println("\n=== ДЕТАЛИЗАЦИЯ L02 (первые 5) ===")
		count := 0
		for l02Code, l01Codes := range l02Aggregates {
			if count >= 5 {
				break
			}
			fmt.Printf("L02 %s: %d кодов L01\n", l02Code, len(l01Codes))
			count++
		}
		if len(l02Aggregates) > 5 {
			fmt.Printf("... и еще %d агрегатов L02\n", len(l02Aggregates)-5)
		}
	}

	fmt.Println("\n✅ Экспорт завершен успешно!")
}

// buildAggregationStructure строит структуру агрегации из кодов БД
func buildAggregationStructure(allCodes []*models.AggregationCode, logger logger.Logger) (map[string][]string, map[string][]string, error) {
	// Группируем коды по уровням
	l00Codes := make(map[int][]string) // map[parentL01ID][]l00Codes
	l01Codes := make(map[int]string)   // map[l01ID]l01Code
	l02Codes := make(map[int]string)   // map[l02ID]l02Code
	l01Parents := make(map[int]int)    // map[l01ID]parentL02ID

	for _, code := range allCodes {
		switch code.Level {
		case models.CodeLevelL00:
			// Только использованные коды L00
			if code.Status == models.AggregationCodeStatusUsed && code.ParentCodeID != nil {
				l00Codes[*code.ParentCodeID] = append(l00Codes[*code.ParentCodeID], code.Code)
			}
		case models.CodeLevelL01:
			// Только использованные коды L01
			if code.Status == models.AggregationCodeStatusUsed {
				l01Codes[code.ID] = code.Code
				if code.ParentCodeID != nil {
					l01Parents[code.ID] = *code.ParentCodeID
				}
			}
		case models.CodeLevelL02:
			// Только использованные коды L02
			if code.Status == models.AggregationCodeStatusUsed {
				l02Codes[code.ID] = code.Code
			}
		}
	}

	// Создаем структуру для L01 агрегатов (коробки с товарами)
	l01Aggregates := make(map[string][]string)
	for l01ID, l01Code := range l01Codes {
		if l00CodesForL01, exists := l00Codes[l01ID]; exists {
			l01Aggregates[l01Code] = l00CodesForL01
		}
	}

	// Создаем структуру для L02 агрегатов (паллеты с коробками)
	l02Aggregates := make(map[string][]string)
	for l02ID, l02Code := range l02Codes {
		var l01CodesForL02 []string

		// Ищем все L01 коды, которые принадлежат этому L02
		for l01ID, l01Code := range l01Codes {
			if parentL02ID, exists := l01Parents[l01ID]; exists && parentL02ID == l02ID {
				l01CodesForL02 = append(l01CodesForL02, l01Code)
			}
		}

		if len(l01CodesForL02) > 0 {
			l02Aggregates[l02Code] = l01CodesForL02
		}
	}

	logger.Infof("Построена структура агрегации:")
	logger.Infof("  L00 групп: %d", len(l00Codes))
	logger.Infof("  L01 кодов: %d", len(l01Codes))
	logger.Infof("  L02 кодов: %d", len(l02Codes))
	logger.Infof("  L01 агрегатов: %d", len(l01Aggregates))
	logger.Infof("  L02 агрегатов: %d", len(l02Aggregates))

	return l01Aggregates, l02Aggregates, nil
}
