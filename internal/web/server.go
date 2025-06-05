// internal/web/server.go
package web

import (
	"ezline/internal/db"
	"ezline/internal/logger"
	"ezline/internal/service"
	"net/http"
	"os"
	"path/filepath"
)

// Server представляет веб-сервер
type Server struct {
	db              *db.Database
	dataDir         string
	fileManager     *service.FileManager
	scannerManager  *service.ScannerManager
	settingsManager *service.SettingsManager
	logger          logger.Logger
}

// NewServer создает новый веб-сервер
func NewServer(database *db.Database, fileManager *service.FileManager, scannerManager *service.ScannerManager, settingsManager *service.SettingsManager, log logger.Logger) *Server {
	return &Server{
		db:              database,
		fileManager:     fileManager,
		scannerManager:  scannerManager,
		settingsManager: settingsManager,
		logger:          log.WithFields(logger.Field{Key: "component", Value: "web"}),
	}
}

// Start запускает веб-сервер на указанном адресе
func (s *Server) Start(addr string) error {
	// Регистрируем обработчики
	http.HandleFunc("/", s.handleHome)
	http.HandleFunc("/tasks", s.handleTasks)
	http.HandleFunc("/tasks/", s.handleTasksWithID)
	http.HandleFunc("/tasks/create", s.handleCreateTask)
	http.HandleFunc("/files/list", s.handleFilesList)
	http.HandleFunc("/active", s.handleActiveTask)
	http.HandleFunc("/active/status", s.handleScannerStatus)
	http.HandleFunc("/active/progress", s.handleProgressBar)
	http.HandleFunc("/active/scan/button", s.handleScannerButton)
	http.HandleFunc("/active/last-scan", s.handleLastScan)
	http.HandleFunc("/active/rejected-codes", s.handleRejectedCodes)
	http.HandleFunc("/active/scan/start", s.handleStartScanning)
	http.HandleFunc("/active/scan/stop", s.handleStopScanning)
	http.HandleFunc("/active/complete", s.handleCompleteTask)

	// Добавляем маршруты для настроек
	http.HandleFunc("/settings", s.handleSettingsPage)          // Для отображения страницы
	http.HandleFunc("/settings/update", s.handleSettingsUpdate) // Для обновления настроек

	// Обрабатываем статические файлы
	staticDir := filepath.Join(s.dataDir, "../static")
	if _, err := os.Stat(staticDir); os.IsNotExist(err) {
		s.logger.Infof("Статическая директория %s не существует, создаем...", staticDir)
		os.MkdirAll(staticDir, 0755)
	}
	http.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir(staticDir))))

	// Запускаем сервер
	s.logger.Infof("Запуск HTTP-сервера на %s", addr)
	return http.ListenAndServe(addr, nil)
}
