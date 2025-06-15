package main

import (
	"fmt"

	"ezline/internal/db"
	"ezline/internal/logger"
	"ezline/internal/service"
)

func main() {
	fmt.Println("=== ТЕСТ ПЕРЕНОСА ФАЙЛА АГРЕГАЦИИ В БД ===")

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
		"test-line-id",
		log,
	)

	// Путь к тестовому файлу агрегации
	testFile := "data/incoming/IN_AGGREGATION_3fc4a662-46bd-11f0-a20f-e9dbffb879f4.xml"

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

	fmt.Println("\n🎉 ТЕСТ ЗАВЕРШЕН УСПЕШНО!")
	fmt.Println("Метод ProcessAggregationFileToDatabase работает корректно.")
}
