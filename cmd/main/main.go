// main.go
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"ezline/internal/config"
	"ezline/internal/db"
	"ezline/internal/logger"
	"ezline/internal/service"
	"ezline/internal/web"
)

var log logger.Logger

func main() {
	// Инициализируем логгер
	setupLogger()

	log.Info("Запуск EZLine...")

	// Parsing flags
	configFile := flag.String("config", "config.json", "Path to configuration file")
	flag.Parse()

	log.Infof("Загрузка конфигурации из %s", *configFile)
	cfg, err := config.LoadConfig(*configFile)
	if err != nil {
		log.Fatalf("Ошибка загрузки конфигурации: %v", err)
	}

	// Создаем необходимые директории
	createDirs(cfg.DataDir, cfg.IncomingDir, cfg.OutgoingDir, cfg.ArchiveDir)

	// Подключаемся к базе данных
	log.Info("Подключение к базе данных...")
	database, err := db.Connect(filepath.Join(cfg.DataDir, "ezline.db"))
	if err != nil {
		log.Fatalf("Ошибка подключения к базе данных: %v", err)
	}
	defer database.Close()

	// Создаем менеджер настроек
	settingsManager, err := service.NewSettingsManager(database)
	if err != nil {
		log.Fatalf("Ошибка создания менеджера настроек: %v", err)
	}

	// Создаем менеджер файлов
	fileManager := service.NewFileManager(cfg.IncomingDir, cfg.OutgoingDir, cfg.ArchiveDir, cfg.LineID, log)

	// Создаем менеджер сканирования
	scannerManager := service.NewScannerManager(
		database,
		cfg.CameraAddress,
		cfg.CameraScanCommand,
		cfg.CameraAnswerNoRead,
		cfg.PLCAddress,
		cfg.SensorAddress,
		cfg.RejectorAddress,
		cfg.GreenLampAddress,
		cfg.RedLampAddress,
		settingsManager,
		log,
	)

	// Создаем менеджер агрегации
	aggregationManager := service.NewAggregationManager(
		database,
		cfg.CameraAddress,
		cfg.CameraScanCommand,
		cfg.CameraAnswerNoRead,
		cfg.PrinterAddress,
		log,
	)

	// Запускаем веб-сервер
	server := web.NewServer(database, fileManager, scannerManager, aggregationManager, settingsManager, log)
	log.Infof("Сервер запущен на http://localhost:%s", cfg.ServerPort)
	if err := server.Start(":" + cfg.ServerPort); err != nil {
		log.Fatalf("Ошибка запуска сервера: %v", err)
	}
}

// setupLogger настраивает логирование
func setupLogger() {
	// Создаем директорию для логов
	logDir := "logs"
	if err := os.MkdirAll(logDir, 0755); err != nil {
		fmt.Printf("Ошибка создания директории для логов: %v\n", err)
		os.Exit(1)
	}

	// Настраиваем логирование в файл
	fileWriter, err := logger.SetupFileLogging(logDir, "ezline.log")
	if err != nil {
		fmt.Printf("Ошибка настройки логирования в файл: %v\n", err)
		os.Exit(1)
	}

	// Создаем логгер с выводом в консоль и файл
	log = logger.New("info", os.Stdout, fileWriter)
}

// createDirs создает необходимые директории
func createDirs(baseDir, incomingDir, outgoingDir, archiveDir string) {
	dirs := []string{
		baseDir,
		incomingDir,
		outgoingDir,
		archiveDir,
	}

	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			log.Fatalf("Не удалось создать директорию %s: %v", dir, err)
		}
	}
}
