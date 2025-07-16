package main

import (
	"ezline/internal/config"
	"ezline/internal/db"
	"ezline/internal/logger"
	"ezline/internal/service"
	"fmt"
	"log"
	"time"
)

// clearAggregationData очищает таблицы агрегации для чистого теста
func clearAggregationData(database *db.Database, logger logger.Logger) error {
	fmt.Println("🧹 Очистка данных агрегации...")

	if err := database.ClearAggregationData(); err != nil {
		return fmt.Errorf("ошибка очистки данных агрегации: %v", err)
	}

	fmt.Println("✅ Данные агрегации очищены")
	return nil
}

// generateAggregationOutputFile генерирует выходной файл агрегации L01 (используя FileManager)
func generateAggregationOutputFile(database *db.Database, fileManager *service.FileManager, taskID string, logger logger.Logger) error {
	outputPath, err := fileManager.GenerateAggregationL01OutputFile(database, taskID)
	if err != nil {
		return fmt.Errorf("ошибка генерации файла L01: %v", err)
	}
	fmt.Printf("✅ Выходной файл L01 создан: %s\n", outputPath)
	return nil
}

// generateAggregationL02OutputFile генерирует выходной файл агрегации L02 (используя FileManager)
func generateAggregationL02OutputFile(database *db.Database, fileManager *service.FileManager, taskID string, logger logger.Logger) error {
	outputPath, err := fileManager.GenerateAggregationL02OutputFile(database, taskID)
	if err != nil {
		return fmt.Errorf("ошибка генерации файла L02: %v", err)
	}
	fmt.Printf("✅ Выходной файл L02 создан: %s\n", outputPath)
	return nil
}

func main() {
	fmt.Println("=== Тест AggregationManager ===")

	// Загружаем конфигурацию
	cfg, err := config.LoadConfig("config.json")
	if err != nil {
		log.Fatalf("Ошибка загрузки конфигурации: %v", err)
	}

	// Инициализируем логгер
	appLogger := logger.New("info")

	// Подключаемся к базе данных
	database, err := db.Connect("data/ezline.db")
	if err != nil {
		log.Fatalf("Ошибка подключения к БД: %v", err)
	}
	defer database.Close()

	// Очищаем данные агрегации перед тестом
	if err := clearAggregationData(database, appLogger); err != nil {
		log.Fatalf("❌ Ошибка очистки данных: %v", err)
	}

	// ШАГ 1: Обрабатываем файл агрегации
	fmt.Println("🔄 Обработка файла агрегации...")

	// Создаем FileManager для обработки файлов
	fileManager := service.NewFileManager(
		"data/incoming",
		"data/outgoing",
		"data/archive",
		cfg.LineID,
		appLogger,
	)

	// Путь к тестовому файлу агрегации
	testFile := "data/incoming/IN_AGGREGATION_6c58e3d1-46bc-11f0-a20f-e9dbffb879f4.xml"

	// Обрабатываем файл и получаем ID задачи
	taskID, codesCount, err := fileManager.ProcessAggregationFileToDatabase(testFile, database)
	if err != nil {
		log.Fatalf("❌ Ошибка обработки файла: %v", err)
	}

	fmt.Printf("✅ Файл обработан! TaskID: %s, кодов: %d\n", taskID, codesCount)

	// ШАГ 2: Создаем AggregationManager
	fmt.Println("🔧 Создание AggregationManager...")
	aggregationManager := service.NewAggregationManager(
		database,
		cfg.CameraAddress,
		cfg.CameraScanCommand,
		cfg.CameraAnswerNoRead,
		cfg.PrinterAddress,
		cfg.CodeLength,
		appLogger,
	)

	// ШАГ 3: Устанавливаем ID задачи из обработанного файла
	aggregationManager.SetTaskID(taskID)

	// ШАГ 4: Запускаем циклическое сканирование
	fmt.Println("▶️ Запуск агрегации...")
	if err := aggregationManager.Start(); err != nil {
		log.Fatalf("❌ Ошибка запуска агрегации: %v", err)
	}

	fmt.Println("✅ Агрегация запущена!")
	fmt.Printf("📊 Статус: %t\n", aggregationManager.IsRunning())

	// Показываем информацию о текущей задаче
	if task := aggregationManager.GetCurrentTask(); task != nil {
		fmt.Printf("📋 Активная задача:\n")
		fmt.Printf("   ID: %s\n", task.ID)
		fmt.Printf("   GTIN: %s (%s)\n", task.GTIN, task.GTINName)
		fmt.Printf("   Уровень: %s\n", task.Level)
		fmt.Printf("   Режим: %s\n", task.Mode)
		fmt.Printf("   Кодов L00 на коробку: %d\n", task.L00Per01)
		fmt.Printf("   Коробок на паллету: %d\n", task.L01Per02)
	}

	// Демонстрируем работу циклического сканирования
	fmt.Println("⏱️ Работаем 15 секунд (циклическое сканирование каждые 2 сек)...")
	fmt.Println("   Manager будет сканировать коды и проверять количество для агрегации")
	time.Sleep(15 * time.Second)

	// Останавливаем
	fmt.Println("⏹️ Остановка агрегации...")
	if err := aggregationManager.Stop(); err != nil {
		log.Printf("❌ Ошибка остановки агрегации: %v", err)
	}

	fmt.Println("✅ Агрегация остановлена!")
	fmt.Printf("📊 Статус: %t\n", aggregationManager.IsRunning())

	// ШАГ 5: Генерируем выходной файл агрегации L01
	fmt.Println("📄 Генерация выходного файла агрегации L01...")
	if err := generateAggregationOutputFile(database, fileManager, taskID, appLogger); err != nil {
		log.Printf("❌ Ошибка генерации выходного файла: %v", err)
	}

	// ШАГ 6: Генерируем выходной файл агрегации L02
	fmt.Println("📄 Генерация выходного файла агрегации L02...")
	if err := generateAggregationL02OutputFile(database, fileManager, taskID, appLogger); err != nil {
		log.Printf("❌ Ошибка генерации выходного файла L02: %v", err)
	}

	fmt.Println("🎉 Тест завершен!")
}
