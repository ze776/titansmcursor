// main.go
package main

import (
	"flag"
	"log"
	"os"
	"path/filepath"

	"filemarker/internal/config"
	"filemarker/internal/db"
	"filemarker/internal/service"
	"filemarker/internal/web"
)

func main() {
	log.Println("Запуск FileMarker...")

	// Парсим флаги командной строки
	configPath := flag.String("config", "config.json", "Путь к файлу конфигурации")
	flag.Parse()

	// Загружаем конфигурацию
	cfg, err := config.LoadConfig(*configPath)
	if err != nil {
		log.Fatalf("Ошибка загрузки конфигурации: %v", err)
	}

	// Создаем необходимые директории
	createDirs(cfg.DataDir, cfg.IncomingDir, cfg.OutgoingDir, cfg.ArchiveDir)

	// Подключаемся к базе данных
	database, err := db.Connect(filepath.Join(cfg.DataDir, "filemarker.db"))
	if err != nil {
		log.Fatalf("Ошибка подключения к базе данных: %v", err)
	}
	defer database.Close()

	// Создаем менеджер файлов
	fileManager := service.NewFileManager(cfg.IncomingDir, cfg.OutgoingDir, cfg.ArchiveDir)

	// Создаем менеджер сканирования
	scannerManager := service.NewScannerManager(
		database,
		cfg.CameraAddress,
		cfg.CameraScanCommand,
		cfg.PLCAddress,
		cfg.SensorAddress,
		cfg.RejectorAddress,
		cfg.ScanDelay,
		cfg.RejectionDuration,
	)

	// Запускаем веб-сервер
	server := web.NewServer(database, fileManager, scannerManager)
	log.Printf("Сервер запущен на http://localhost:%s", cfg.ServerPort)
	if err := server.Start(":" + cfg.ServerPort); err != nil {
		log.Fatalf("Ошибка запуска сервера: %v", err)
	}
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
