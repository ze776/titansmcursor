package main

import (
	"fmt"
	"os"

	"ezline/internal/logger"
	"ezline/internal/models"
	"ezline/internal/service"
)

func main() {
	fmt.Println("=== ТЕСТ ПАРСЕРА ФАЙЛОВ АГРЕГАЦИИ ===")
	fmt.Println()

	// Проверяем, что передан путь к файлу
	if len(os.Args) < 2 {
		fmt.Println("Использование: go run main.go <путь_к_файлу_IN_AGGREGATION>")
		fmt.Println("Пример: go run main.go ../../docs/IN_AGGREGATION_6c58e3d1-46bc-11f0-a20f-e9dbffb879f4.xml")
		return
	}

	filePath := os.Args[1]
	fmt.Printf("Тестируем парсер на файле: %s\n\n", filePath)

	// Создаем простой логгер для демонстрации
	testLogger := &TestLogger{}

	// Создаем FileManager
	fileManager := service.NewFileManager(
		"data/incoming", // incoming dir
		"data/outgoing", // outgoing dir
		"data/archive",  // archive dir
		"test-line-id",  // config line ID
		testLogger,      // logger
	)

	fmt.Println("=== ПАРСИНГ ФАЙЛА АГРЕГАЦИИ ===")

	// Парсим файл агрегации
	task, codes, err := fileManager.ParseAggregationFile(filePath)
	if err != nil {
		fmt.Printf("❌ ОШИБКА ПАРСИНГА: %v\n", err)
		return
	}

	fmt.Println("✅ ФАЙЛ УСПЕШНО ОБРАБОТАН!")
	fmt.Println()

	// Показываем информацию о задаче
	fmt.Println("=== ИНФОРМАЦИЯ О ЗАДАЧЕ АГРЕГАЦИИ ===")
	fmt.Printf("ID задачи: %s\n", task.ID)
	fmt.Printf("DocumentID: %s\n", task.DocumentID)
	fmt.Printf("GTIN: %s (%s)\n", task.GTIN, task.GTINName)
	fmt.Printf("Статус: %s\n", task.Status)
	fmt.Printf("Режим агрегации: %s\n", task.Level)
	fmt.Printf("Шаблон L01: %s\n", task.L01Template)
	fmt.Printf("Режим получения кодов: %s\n", task.Mode)
	fmt.Println()

	fmt.Println("=== КОЛИЧЕСТВЕННАЯ ИНФОРМАЦИЯ ===")
	fmt.Printf("L00 (индивидуальные): всего=%d, товаров в коробку=%d\n",
		task.L00All, task.L00Per01)
	fmt.Printf("L01 (коробки): всего=%d\n", task.L01All)
	fmt.Printf("L02 (паллеты): всего=%d, коробок в паллету=%d\n",
		task.L02All, task.L01Per02)
	fmt.Println()

	// Анализируем коды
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

	fmt.Println("=== СОЗДАННЫЕ КОДЫ ===")
	fmt.Printf("Всего кодов создано: %d\n", len(codes))
	fmt.Printf("  L00 (индивидуальные): %d кодов\n", l00Count)
	fmt.Printf("  L01 (коробки): %d кодов\n", l01Count)
	fmt.Printf("  L02 (паллеты): %d кодов\n", l02Count)
	fmt.Println()

	// Показываем примеры кодов
	if l00Count > 0 {
		fmt.Println("Примеры кодов L00 (первые 3):")
		count := 0
		for _, code := range codes {
			if code.Level == "l_00" && count < 3 {
				fmt.Printf("  %d. %s (статус: %s)\n", count+1, code.Code, code.Status)
				count++
			}
		}
		if l00Count > 3 {
			fmt.Printf("  ... и еще %d кодов L00\n", l00Count-3)
		}
		fmt.Println()
	}

	if l01Count > 0 {
		fmt.Println("Примеры кодов L01 (первые 3):")
		count := 0
		for _, code := range codes {
			if code.Level == "l_01" && count < 3 {
				fmt.Printf("  %d. %s (статус: %s)\n", count+1, code.Code, code.Status)
				count++
			}
		}
		if l01Count > 3 {
			fmt.Printf("  ... и еще %d кодов L01\n", l01Count-3)
		}
		fmt.Println()
	}

	if l02Count > 0 {
		fmt.Println("Коды L02:")
		count := 0
		for _, code := range codes {
			if code.Level == "l_02" {
				fmt.Printf("  %d. %s (статус: %s)\n", count+1, code.Code, code.Status)
				count++
			}
		}
		fmt.Println()
	}

	fmt.Println("=== ПРОГРЕСС ВЫПОЛНЕНИЯ ===")
	fmt.Printf("L00 обработано: %d из %d\n", task.L00Processed, task.L00All)
	fmt.Printf("L01 создано: %d из %d\n", task.L01Created, task.L01All)
	fmt.Printf("L02 создано: %d из %d\n", task.L02Created, task.L02All)

	if task.L00All > 0 {
		progress := float64(task.L00Processed) / float64(task.L00All) * 100
		fmt.Printf("Общий прогресс: %.1f%%\n", progress)
	}

	fmt.Println()
	fmt.Println("=== ДЕМОНСТРАЦИЯ ГЕНЕРАЦИИ РЕЗУЛЬТАТА ===")

	// Создаем пример L01 агрегатов (коробки с товарами)
	l01Aggregates := make(map[string][]string)
	l02Aggregates := make(map[string][]string)

	// Группируем L00 коды в L01 агрегаты (по 12 штук в коробку согласно задаче)
	aggregateL01Count := 0
	var currentL01Code string
	var currentL00Codes []string

	for _, code := range codes {
		if code.Level == "l_00" {
			if len(currentL00Codes) == 0 {
				aggregateL01Count++
				currentL01Code = fmt.Sprintf("L01_box_%d_%s", aggregateL01Count, task.DocumentID)
			}

			currentL00Codes = append(currentL00Codes, code.Code)

			// Когда набрали 12 кодов, сохраняем L01 агрегат
			if len(currentL00Codes) == task.L00Per01 {
				l01Aggregates[currentL01Code] = currentL00Codes
				currentL00Codes = nil
			}
		}
	}

	// Если остались неполные L01 агрегаты
	if len(currentL00Codes) > 0 {
		l01Aggregates[currentL01Code] = currentL00Codes
	}

	// Группируем L01 коды в L02 агрегаты (по 2 коробки на паллету)
	if task.Level == models.AggregationLevelFull {
		aggregateL02Count := 0
		var currentL02Code string
		var currentL01Codes []string

		for l01Code := range l01Aggregates {
			if len(currentL01Codes) == 0 {
				aggregateL02Count++
				currentL02Code = fmt.Sprintf("L02_pallet_%d_%s", aggregateL02Count, task.DocumentID)
			}

			currentL01Codes = append(currentL01Codes, l01Code)

			// Когда набрали 2 коробки, сохраняем L02 агрегат
			if len(currentL01Codes) == task.L01Per02 {
				l02Aggregates[currentL02Code] = currentL01Codes
				currentL01Codes = nil
			}
		}

		// Если остались неполные L02 агрегаты
		if len(currentL01Codes) > 0 {
			l02Aggregates[currentL02Code] = currentL01Codes
		}
	}

	// Генерируем файлы результатов
	resultPaths, err := fileManager.GenerateAggregationResultFiles(task, l01Aggregates, l02Aggregates)
	if err != nil {
		fmt.Printf("❌ ОШИБКА ГЕНЕРАЦИИ РЕЗУЛЬТАТА: %v\n", err)
	} else {
		fmt.Printf("✅ Создано файлов результатов агрегации: %d\n", len(resultPaths))
		for i, path := range resultPaths {
			fmt.Printf("   %d. %s\n", i+1, path)
		}
	}

	fmt.Println()
	fmt.Println("🎉 ДЕМОНСТРАЦИЯ ПАРСЕРА ЗАВЕРШЕНА!")
}

// TestLogger простая реализация логгера для тестирования
type TestLogger struct{}

func (tl *TestLogger) Debug(args ...interface{}) {
	fmt.Print("[DEBUG] ")
	fmt.Println(args...)
}

func (tl *TestLogger) Debugf(format string, args ...interface{}) {
	fmt.Print("[DEBUG] ")
	fmt.Printf(format, args...)
	fmt.Println()
}

func (tl *TestLogger) Info(args ...interface{}) {
	fmt.Print("[INFO] ")
	fmt.Println(args...)
}

func (tl *TestLogger) Infof(format string, args ...interface{}) {
	fmt.Print("[INFO] ")
	fmt.Printf(format, args...)
	fmt.Println()
}

func (tl *TestLogger) Warn(args ...interface{}) {
	fmt.Print("[WARN] ")
	fmt.Println(args...)
}

func (tl *TestLogger) Warnf(format string, args ...interface{}) {
	fmt.Print("[WARN] ")
	fmt.Printf(format, args...)
	fmt.Println()
}

func (tl *TestLogger) Error(args ...interface{}) {
	fmt.Print("[ERROR] ")
	fmt.Println(args...)
}

func (tl *TestLogger) Errorf(format string, args ...interface{}) {
	fmt.Print("[ERROR] ")
	fmt.Printf(format, args...)
	fmt.Println()
}

func (tl *TestLogger) Fatal(args ...interface{}) {
	fmt.Print("[FATAL] ")
	fmt.Println(args...)
	os.Exit(1)
}

func (tl *TestLogger) Fatalf(format string, args ...interface{}) {
	fmt.Print("[FATAL] ")
	fmt.Printf(format, args...)
	fmt.Println()
	os.Exit(1)
}

// WithFields добавляет поля к логгеру (для соответствия интерфейсу)
func (tl *TestLogger) WithFields(fields ...logger.Field) logger.Logger {
	// Для простоты возвращаем тот же логгер
	return tl
}
