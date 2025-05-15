// internal/web/server.go
package web

import (
	"filemarker/internal/db"
	"filemarker/internal/service"
	"log"
	"net/http"
	"os"
	"path/filepath"
)

// Server представляет веб-сервер
type Server struct {
	db             *db.Database
	dataDir        string
	fileManager    *service.FileManager
	scannerManager *service.ScannerManager
}

// internal/web/server.go (обновление конструктора)
// NewServer создает новый веб-сервер
func NewServer(database *db.Database, fileManager *service.FileManager, scannerManager *service.ScannerManager) *Server {
	return &Server{
		db:             database,
		fileManager:    fileManager,
		scannerManager: scannerManager,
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
	http.HandleFunc("/active/last-scan", s.handleLastScan)
	http.HandleFunc("/active/scan/start", s.handleStartScanning)
	http.HandleFunc("/active/scan/stop", s.handleStopScanning)
	http.HandleFunc("/active/complete", s.handleCompleteTask)

	// Обрабатываем статические файлы
	staticDir := filepath.Join(s.dataDir, "../static")
	if _, err := os.Stat(staticDir); os.IsNotExist(err) {
		log.Printf("Статическая директория %s не существует, создаем...", staticDir)
		os.MkdirAll(staticDir, 0755)
	}
	http.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir(staticDir))))

	// Запускаем сервер
	return http.ListenAndServe(addr, nil)
}
