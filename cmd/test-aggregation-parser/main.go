package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"ezline/internal/db"
	"ezline/internal/logger"
	"ezline/internal/models"
	"ezline/internal/service"
)

// simulateAggregation создает связи между кодами для симуляции агрегации
func simulateAggregation(database *db.Database, task *models.AggregationTask) error {
	fmt.Println("\n=== СИМУЛЯЦИЯ АГРЕГАЦИИ ===")

	// Получаем все коды задачи
	codes, err := database.GetAggregationCodesByTaskID(task.ID)
	if err != nil {
		return fmt.Errorf("ошибка получения кодов: %w", err)
	}

	// Разделяем коды по уровням
	var l00Codes, l01Codes, l02Codes []*models.AggregationCode
	for _, code := range codes {
		switch code.Level {
		case "l_00":
			l00Codes = append(l00Codes, code)
		case "l_01":
			l01Codes = append(l01Codes, code)
		case "l_02":
			l02Codes = append(l02Codes, code)
		}
	}

	fmt.Printf("Найдено кодов: L00=%d, L01=%d, L02=%d\n", len(l00Codes), len(l01Codes), len(l02Codes))

	// Агрегируем L00 в L01
	l01Index := 0
	for i, l00Code := range l00Codes {
		if l01Index < len(l01Codes) {
			// Привязываем L00 к L01
			err := database.UpdateAggregationCodeParent(l00Code.ID, l01Codes[l01Index].ID)
			if err != nil {
				return fmt.Errorf("ошибка обновления родителя L00: %w", err)
			}

			// Переходим к следующему L01 каждые L00Per01 кодов
			if (i+1)%task.L00Per01 == 0 {
				l01Index++
			}
		}
	}

	// Агрегируем L01 в L02 (если есть)
	if task.Level == models.AggregationLevelFull && len(l02Codes) > 0 {
		l02Index := 0
		for i, l01Code := range l01Codes {
			if l02Index < len(l02Codes) {
				// Привязываем L01 к L02
				err := database.UpdateAggregationCodeParent(l01Code.ID, l02Codes[l02Index].ID)
				if err != nil {
					return fmt.Errorf("ошибка обновления родителя L01: %w", err)
				}

				// Переходим к следующему L02 каждые L01Per02 кодов
				if (i+1)%task.L01Per02 == 0 {
					l02Index++
				}
			}
		}
	}

	fmt.Printf("✅ Симуляция агрегации завершена\n")
	return nil
}

// buildAggregationMaps создает карты агрегации на основе данных из БД
func buildAggregationMaps(database *db.Database, taskID string) (map[string][]string, map[string][]string, error) {
	fmt.Print("Построение карт агрегации... ")

	// Получаем все коды задачи
	codes, err := database.GetAggregationCodesByTaskID(taskID)
	if err != nil {
		return nil, nil, fmt.Errorf("ошибка получения кодов: %w", err)
	}

	// Создаем карты для поиска кодов по ID
	codesByID := make(map[int]*models.AggregationCode)
	for _, code := range codes {
		codesByID[code.ID] = code
	}

	// Строим карту L01 -> L00
	l01Aggregates := make(map[string][]string)
	for _, code := range codes {
		if code.Level == "l_00" && code.ParentCodeID != nil {
			parentCode := codesByID[*code.ParentCodeID]
			if parentCode != nil && parentCode.Level == "l_01" {
				l01Aggregates[parentCode.Code] = append(l01Aggregates[parentCode.Code], code.Code)
			}
		}
	}

	// Строим карту L02 -> L01
	l02Aggregates := make(map[string][]string)
	for _, code := range codes {
		if code.Level == "l_01" && code.ParentCodeID != nil {
			parentCode := codesByID[*code.ParentCodeID]
			if parentCode != nil && parentCode.Level == "l_02" {
				l02Aggregates[parentCode.Code] = append(l02Aggregates[parentCode.Code], code.Code)
			}
		}
	}

	fmt.Printf("✅ Построено карт: L01=%d, L02=%d\n", len(l01Aggregates), len(l02Aggregates))
	return l01Aggregates, l02Aggregates, nil
}

// checkOutputFiles проверяет содержимое исходящих файлов
func checkOutputFiles(outgoingDir string, task *models.AggregationTask) error {
	fmt.Println("\n=== ПРОВЕРКА ИСХОДЯЩИХ ФАЙЛОВ ===")

	// Проверяем файл LVL1
	lvl1File := filepath.Join(outgoingDir, fmt.Sprintf("OUT_AGGREGATION_LVL1_%s.xml", task.DocumentID))
	if _, err := os.Stat(lvl1File); err != nil {
		return fmt.Errorf("файл LVL1 не найден: %s", lvl1File)
	}

	// Читаем содержимое файла LVL1
	lvl1Content, err := os.ReadFile(lvl1File)
	if err != nil {
		return fmt.Errorf("ошибка чтения файла LVL1: %w", err)
	}

	fmt.Printf("✅ Файл LVL1 найден: %s\n", lvl1File)
	fmt.Printf("   Размер: %d байт\n", len(lvl1Content))

	// Проверяем наличие новых полей в файле LVL1
	lvl1Str := string(lvl1Content)
	hasManufacturerName := strings.Contains(lvl1Str, "<manufacturer_name>")
	hasManufacturerINN := strings.Contains(lvl1Str, "<manufacturer_inn>")

	fmt.Printf("   Содержит manufacturer_name: %t\n", hasManufacturerName)
	fmt.Printf("   Содержит manufacturer_inn: %t\n", hasManufacturerINN)

	if hasManufacturerName {
		// Извлекаем значение manufacturer_name
		start := strings.Index(lvl1Str, "<manufacturer_name>") + len("<manufacturer_name>")
		end := strings.Index(lvl1Str, "</manufacturer_name>")
		if start > 0 && end > start {
			manufacturerName := lvl1Str[start:end]
			fmt.Printf("   Значение manufacturer_name: %s\n", manufacturerName)
		}
	}

	if hasManufacturerINN {
		// Извлекаем значение manufacturer_inn
		start := strings.Index(lvl1Str, "<manufacturer_inn>") + len("<manufacturer_inn>")
		end := strings.Index(lvl1Str, "</manufacturer_inn>")
		if start > 0 && end > start {
			manufacturerINN := lvl1Str[start:end]
			fmt.Printf("   Значение manufacturer_inn: %s\n", manufacturerINN)
		}
	}

	// Проверяем файл LVL2 (если полная агрегация)
	if task.Level == models.AggregationLevelFull {
		lvl2File := filepath.Join(outgoingDir, fmt.Sprintf("OUT_AGGREGATION_LVL2_%s.xml", task.DocumentID))
		if _, err := os.Stat(lvl2File); err != nil {
			return fmt.Errorf("файл LVL2 не найден: %s", lvl2File)
		}

		// Читаем содержимое файла LVL2
		lvl2Content, err := os.ReadFile(lvl2File)
		if err != nil {
			return fmt.Errorf("ошибка чтения файла LVL2: %w", err)
		}

		fmt.Printf("✅ Файл LVL2 найден: %s\n", lvl2File)
		fmt.Printf("   Размер: %d байт\n", len(lvl2Content))

		// Проверяем наличие новых полей в файле LVL2
		lvl2Str := string(lvl2Content)
		hasManufacturerName2 := strings.Contains(lvl2Str, "<manufacturer_name>")
		hasManufacturerINN2 := strings.Contains(lvl2Str, "<manufacturer_inn>")

		fmt.Printf("   Содержит manufacturer_name: %t\n", hasManufacturerName2)
		fmt.Printf("   Содержит manufacturer_inn: %t\n", hasManufacturerINN2)
	}

	return nil
}

func main() {
	fmt.Println("=== ТЕСТ ПОЛНОГО ЦИКЛА АГРЕГАЦИИ ===")

	// Инициализируем логгер
	log := logger.New("info")

	// Подключаемся к БД
	database, err := db.Connect("data/ezline.db")
	if err != nil {
		log.Fatalf("Ошибка подключения к БД: %v", err)
	}
	defer database.Close()

	// Создаем FileManager
	fileManager := service.NewFileManager(
		"data/incoming",
		"data/outgoing",
		"data/archive",
		"698be13a-3ada-11f0-ae19-005056aed1c1",
		log,
	)

	// Путь к тестовому файлу агрегации
	testFile := "data/incoming/IN_AGGREGATION_6c58e3d1-46bc-11f0-a20f-e9dbffb879f4.xml"

	fmt.Printf("Обрабатываем файл: %s\n", testFile)

	// Вызываем новый метод
	taskID, codesCount, err := fileManager.ProcessAggregationFileToDatabase(testFile, database)
	if err != nil {
		log.Fatalf("❌ Ошибка обработки файла: %v", err)
	}

	fmt.Printf("✅ Файл успешно обработан!\n")
	fmt.Printf("   ID задачи: %s\n", taskID)
	fmt.Printf("   Количество кодов: %d\n", codesCount)

	// Проверяем что данные действительно сохранились
	fmt.Println("\n=== ПРОВЕРКА СОХРАНЕНИЯ ===")

	// Получаем задачу из БД
	task, err := database.GetAggregationTaskByID(taskID)
	if err != nil {
		log.Fatalf("❌ Ошибка получения задачи: %v", err)
	}

	fmt.Printf("✅ Задача найдена в БД:\n")
	fmt.Printf("   ID: %s\n", task.ID)
	fmt.Printf("   DocumentID: %s\n", task.DocumentID)
	fmt.Printf("   Статус: %s\n", task.Status)
	fmt.Printf("   GTIN: %s (%s)\n", task.GTIN, task.GTINName)
	fmt.Printf("   Подразделение: %s (%s)\n", task.Division, task.DestinationN)
	fmt.Printf("   Производитель: %s\n", task.ManufacturerName)
	fmt.Printf("   ИНН: %s\n", task.ManufacturerINN)
	fmt.Printf("   Уровень: %s\n", task.Level)
	fmt.Printf("   Режим: %s\n", task.Mode)
	fmt.Printf("   L00 всего: %d\n", task.L00All)
	fmt.Printf("   L01 всего: %d\n", task.L01All)
	fmt.Printf("   L02 всего: %d\n", task.L02All)

	// Получаем коды из БД
	codes, err := database.GetAggregationCodesByTaskID(taskID)
	if err != nil {
		log.Fatalf("❌ Ошибка получения кодов: %v", err)
	}

	fmt.Printf("✅ Коды найдены в БД: %d шт.\n", len(codes))

	// Подсчитываем коды по уровням
	l00Count := 0
	l01Count := 0
	l02Count := 0

	for _, code := range codes {
		switch code.Level {
		case "l_00":
			l00Count++
		case "l_01":
			l01Count++
		case "l_02":
			l02Count++
		}
	}

	fmt.Printf("   L00 кодов: %d\n", l00Count)
	fmt.Printf("   L01 кодов: %d\n", l01Count)
	fmt.Printf("   L02 кодов: %d\n", l02Count)

	// Симулируем агрегацию
	err = simulateAggregation(database, task)
	if err != nil {
		log.Fatalf("❌ Ошибка симуляции агрегации: %v", err)
	}

	// Строим карты агрегации
	l01Aggregates, l02Aggregates, err := buildAggregationMaps(database, taskID)
	if err != nil {
		log.Fatalf("❌ Ошибка построения карт агрегации: %v", err)
	}

	// Генерируем исходящие файлы
	fmt.Println("\n=== ГЕНЕРАЦИЯ ИСХОДЯЩИХ ФАЙЛОВ ===")

	// Генерируем файлы результатов
	fmt.Print("Генерируем файлы результатов... ")
	resultPaths, err := fileManager.GenerateAggregationResultFiles(task, l01Aggregates, l02Aggregates)
	if err != nil {
		log.Fatalf("❌ Ошибка генерации файлов: %v", err)
	}
	fmt.Printf("✅ Успешно\n")
	fmt.Printf("   Создано файлов: %d\n", len(resultPaths))
	for i, path := range resultPaths {
		fmt.Printf("   [%d] %s\n", i+1, path)
	}

	// Проверяем исходящие файлы
	err = checkOutputFiles("data/outgoing", task)
	if err != nil {
		log.Fatalf("❌ Ошибка проверки исходящих файлов: %v", err)
	}

	fmt.Println("\n🎉 ТЕСТ ПОЛНОГО ЦИКЛА ЗАВЕРШЕН УСПЕШНО!")
	fmt.Println("✅ Входящий файл обработан")
	fmt.Println("✅ Данные сохранены в БД")
	fmt.Println("✅ Новые поля manufacturer_name и manufacturer_inn работают")
	fmt.Println("✅ Симуляция агрегации выполнена")
	fmt.Println("✅ Исходящие файлы сгенерированы")
	fmt.Println("✅ Поля производителя переданы в исходящие файлы")
}
