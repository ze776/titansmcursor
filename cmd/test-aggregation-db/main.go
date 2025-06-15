// cmd/test-aggregation-db/main.go
package main

import (
	"fmt"
	"log"
	"os"
	"time"

	"ezline/internal/db"
	"ezline/internal/models"
)

func main() {
	fmt.Println("=== ТЕСТИРОВАНИЕ МЕТОДОВ АГРЕГАЦИИ В БД ===")

	// Создаем временную БД для тестов
	dbPath := "test_aggregation.db"
	defer os.Remove(dbPath) // Удаляем после тестов

	// Подключаемся к БД
	database, err := db.Connect(dbPath)
	if err != nil {
		log.Fatalf("Ошибка подключения к БД: %v", err)
	}
	defer database.Close()

	fmt.Println("✅ БД подключена успешно")

	// Тест 1: Создание задачи агрегации
	fmt.Println("\n=== ТЕСТ 1: Создание задачи агрегации ===")

	task := &models.AggregationTask{
		ID:           "test-task-123",
		DocumentID:   "doc-123",
		Status:       models.AggregationStatusPending,
		Division:     "test-division",
		DestinationN: "Линия тестирования",
		Data:         "15.06.2025",
		Batch:        "test-batch",
		GTINName:     "Тестовый продукт",
		GTIN:         "12345678901234",
		LineID:       "test-line",
		Level:        models.AggregationLevelFull,
		L01Template:  models.L01TemplateGroup,
		Mode:         models.AggregationModePredefined,
		L00All:       24,
		L01All:       4,
		L02All:       1,
		L00Per01:     6,
		L01Per02:     4,
		L00Processed: 0,
		L01Created:   0,
		L02Created:   0,
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}

	err = database.SaveAggregationTask(task)
	if err != nil {
		log.Fatalf("Ошибка сохранения задачи: %v", err)
	}
	fmt.Printf("✅ Задача агрегации сохранена: %s\n", task.ID)

	// Тест 2: Получение задачи по ID
	fmt.Println("\n=== ТЕСТ 2: Получение задачи по ID ===")

	retrievedTask, err := database.GetAggregationTaskByID(task.ID)
	if err != nil {
		log.Fatalf("Ошибка получения задачи: %v", err)
	}

	fmt.Printf("✅ Задача получена: %s\n", retrievedTask.ID)
	fmt.Printf("   DocumentID: %s\n", retrievedTask.DocumentID)
	fmt.Printf("   Статус: %s\n", retrievedTask.Status)
	fmt.Printf("   Режим: %s\n", retrievedTask.Mode)
	fmt.Printf("   Уровень: %s\n", retrievedTask.Level)
	fmt.Printf("   L00: %d, L01: %d, L02: %d\n", retrievedTask.L00All, retrievedTask.L01All, retrievedTask.L02All)

	// Тест 3: Создание кодов агрегации
	fmt.Println("\n=== ТЕСТ 3: Создание кодов агрегации ===")

	codes := []*models.AggregationCode{
		// L00 коды (индивидуальные)
		models.NewAggregationCode(task.ID, "L00_code_001", models.CodeLevelL00),
		models.NewAggregationCode(task.ID, "L00_code_002", models.CodeLevelL00),
		models.NewAggregationCode(task.ID, "L00_code_003", models.CodeLevelL00),
		models.NewAggregationCode(task.ID, "L00_code_004", models.CodeLevelL00),
		models.NewAggregationCode(task.ID, "L00_code_005", models.CodeLevelL00),
		models.NewAggregationCode(task.ID, "L00_code_006", models.CodeLevelL00),

		// L01 коды (коробки)
		models.NewAggregationCode(task.ID, "L01_box_001", models.CodeLevelL01),
		models.NewAggregationCode(task.ID, "L01_box_002", models.CodeLevelL01),
		models.NewAggregationCode(task.ID, "L01_box_003", models.CodeLevelL01),
		models.NewAggregationCode(task.ID, "L01_box_004", models.CodeLevelL01),

		// L02 коды (паллеты)
		models.NewAggregationCode(task.ID, "L02_pallet_001", models.CodeLevelL02),
	}

	err = database.SaveAggregationCodes(codes)
	if err != nil {
		log.Fatalf("Ошибка сохранения кодов: %v", err)
	}
	fmt.Printf("✅ Сохранено кодов: %d\n", len(codes))

	// Тест 4: Получение всех кодов задачи
	fmt.Println("\n=== ТЕСТ 4: Получение всех кодов задачи ===")

	allCodes, err := database.GetAggregationCodesByTaskID(task.ID)
	if err != nil {
		log.Fatalf("Ошибка получения кодов: %v", err)
	}

	fmt.Printf("✅ Получено кодов: %d\n", len(allCodes))

	// Группируем по уровням
	l00Count, l01Count, l02Count := 0, 0, 0
	for _, code := range allCodes {
		switch code.Level {
		case models.CodeLevelL00:
			l00Count++
		case models.CodeLevelL01:
			l01Count++
		case models.CodeLevelL02:
			l02Count++
		}
	}

	fmt.Printf("   L00 кодов: %d\n", l00Count)
	fmt.Printf("   L01 кодов: %d\n", l01Count)
	fmt.Printf("   L02 кодов: %d\n", l02Count)

	// Тест 5: Получение кодов по уровню
	fmt.Println("\n=== ТЕСТ 5: Получение кодов по уровню ===")

	l00Codes, err := database.GetAggregationCodesByLevel(task.ID, models.CodeLevelL00, models.AggregationCodeStatusPending)
	if err != nil {
		log.Fatalf("Ошибка получения L00 кодов: %v", err)
	}

	fmt.Printf("✅ L00 кодов со статусом 'pending': %d\n", len(l00Codes))
	for i, code := range l00Codes {
		if i < 3 { // Показываем первые 3
			fmt.Printf("   %d. %s (статус: %s)\n", i+1, code.Code, code.Status)
		}
	}

	// Тест 6: Обновление статуса кода
	fmt.Println("\n=== ТЕСТ 6: Обновление статуса кода ===")

	if len(l00Codes) > 0 {
		testCode := l00Codes[0]
		fmt.Printf("Изменяем статус кода %s с '%s' на '%s'\n",
			testCode.Code, testCode.Status, models.AggregationCodeStatusUsed)

		err = database.UpdateAggregationCodeStatus(testCode.ID, models.AggregationCodeStatusUsed)
		if err != nil {
			log.Fatalf("Ошибка обновления статуса: %v", err)
		}

		// Проверяем обновление
		updatedCodes, err := database.GetAggregationCodesByLevel(task.ID, models.CodeLevelL00, models.AggregationCodeStatusUsed)
		if err != nil {
			log.Fatalf("Ошибка получения обновленных кодов: %v", err)
		}

		fmt.Printf("✅ Кодов со статусом 'used': %d\n", len(updatedCodes))
	}

	// Тест 7: Обновление задачи агрегации
	fmt.Println("\n=== ТЕСТ 7: Обновление задачи агрегации ===")

	task.Status = models.AggregationStatusProcessing
	task.L00Processed = 6
	task.L01Created = 1
	now := time.Now()
	task.StartedAt = &now

	err = database.UpdateAggregationTask(task)
	if err != nil {
		log.Fatalf("Ошибка обновления задачи: %v", err)
	}

	// Проверяем обновление
	updatedTask, err := database.GetAggregationTaskByID(task.ID)
	if err != nil {
		log.Fatalf("Ошибка получения обновленной задачи: %v", err)
	}

	fmt.Printf("✅ Задача обновлена:\n")
	fmt.Printf("   Статус: %s\n", updatedTask.Status)
	fmt.Printf("   L00 обработано: %d\n", updatedTask.L00Processed)
	fmt.Printf("   L01 создано: %d\n", updatedTask.L01Created)
	fmt.Printf("   Прогресс: %.1f%%\n", updatedTask.GetProgressPercent())

	fmt.Println("\n🎉 ВСЕ ТЕСТЫ ПРОШЛИ УСПЕШНО!")
	fmt.Println("Методы агрегации в БД работают корректно.")
}
