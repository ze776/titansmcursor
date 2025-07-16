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
	db                 *db.Database
	dataDir            string
	fileManager        *service.FileManager
	scannerManager     *service.ScannerManager
	aggregationManager *service.AggregationManager
	settingsManager    *service.SettingsManager
	logger             logger.Logger
}

// NewServer создает новый веб-сервер
func NewServer(database *db.Database, fileManager *service.FileManager, scannerManager *service.ScannerManager, aggregationManager *service.AggregationManager, settingsManager *service.SettingsManager, log logger.Logger) *Server {
	return &Server{
		db:                 database,
		fileManager:        fileManager,
		scannerManager:     scannerManager,
		aggregationManager: aggregationManager,
		settingsManager:    settingsManager,
		logger:             log.WithFields(logger.Field{Key: "component", Value: "web"}),
	}
}

// initializeActiveTasks инициализирует активные задачи при старте сервера
func (s *Server) initializeActiveTasks() {
	s.logger.Info("Инициализация активных задач...")

	// Загружаем активную задачу агрегации, если есть
	activeAggregationTaskID, err := s.db.GetActiveAggregationTask()
	if err != nil {
		s.logger.Errorf("Ошибка при получении активной задачи агрегации: %v", err)
		return
	}

	if activeAggregationTaskID != "" {
		s.logger.Infof("Найдена активная задача агрегации: %s", activeAggregationTaskID)
		s.aggregationManager.SetTaskID(activeAggregationTaskID)
		s.logger.Info("Активная задача агрегации установлена в AggregationManager")
	} else {
		s.logger.Info("Активная задача агрегации не найдена")
	}
}

// Start запускает веб-сервер на указанном адресе
func (s *Server) Start(addr string) error {
	// Инициализируем активные задачи при старте
	s.initializeActiveTasks()
	// Регистрируем обработчики для агрегации
	http.HandleFunc("/", s.handleHome)
	http.HandleFunc("/files", s.handleFilesPage)                                // Страница файлов агрегации
	http.HandleFunc("/files/list", s.handleAggregationFilesList)                // Список файлов агрегации (для HTMX)
	http.HandleFunc("/tasks", s.handleAggregationTasks)                         // Список задач агрегации
	http.HandleFunc("/tasks/", s.handleAggregationTasksWithID)                  // Конкретная задача агрегации
	http.HandleFunc("/tasks/create", s.handleCreateAggregationTask)             // Создание задачи агрегации
	http.HandleFunc("/active", s.handleActiveAggregationTask)                   // Активная задача агрегации
	http.HandleFunc("/active/status", s.handleAggregationStatus)                // Статус агрегации
	http.HandleFunc("/active/progress", s.handleAggregationProgressBar)         // Прогресс агрегации
	http.HandleFunc("/active/scan/button", s.handleAggregationButton)           // Кнопка старт/стоп агрегации
	http.HandleFunc("/active/last-scan", s.handleLastAggregationScan)           // Последнее сканирование
	http.HandleFunc("/active/rejected-codes", s.handleRejectedCodes)            // Проблемные коды (оставляем как есть)
	http.HandleFunc("/active/stats", s.handleAggregationStats)                  // Статистика агрегации
	http.HandleFunc("/active/reprint-label", s.handleReprintLastLabel)          // Повторная печать последней этикетки
	http.HandleFunc("/active/reprint-button", s.handleReprintButton)            // Кнопка повторной печати
	http.HandleFunc("/active/reprint-by-l00", s.handleReprintByL00Code)         // Печать по L00 коду
	http.HandleFunc("/active/scan/start", s.handleStartAggregation)             // Запуск агрегации
	http.HandleFunc("/active/scan/stop", s.handleStopAggregation)               // Остановка агрегации
	http.HandleFunc("/active/complete", s.handleCompleteAggregationTask)        // Завершение задачи агрегации
	http.HandleFunc("/active/force-scan", s.handleForceAggregationScan)         // Принудительное сканирование для неполного короба
	http.HandleFunc("/active/force-confirm", s.handleForceAggregationConfirm)   // Подтверждение принудительной агрегации
	http.HandleFunc("/active/partial-boxes/toggle", s.handlePartialBoxesToggle) // Переключение режима неполных коробов
	http.HandleFunc("/active/partial-boxes/status", s.handlePartialBoxesStatus) // Статус режима неполных коробов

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
