// internal/web/handlers.go
package web

import (
	"filemarker/internal/models"
	"filemarker/templates"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
)

// handleHome обрабатывает запрос на главную страницу
func (s *Server) handleHome(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	component := templates.Home()
	component.Render(r.Context(), w)
}

// handleTasks обрабатывает запрос на страницу со списком заданий
func (s *Server) handleTasks(w http.ResponseWriter, r *http.Request) {
	// При POST запросе создаем новое задание
	if r.Method == http.MethodPost {
		s.handleCreateTask(w, r)
		return
	}

	// Получаем список заданий
	tasks, err := s.db.GetAllTasks()
	if err != nil {
		http.Error(w, "Ошибка при получении списка заданий: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Получаем список файлов
	files, err := s.fileManager.ListMarkFiles()
	if err != nil {
		http.Error(w, "Ошибка при получении списка файлов: "+err.Error(), http.StatusInternalServerError)
		return
	}

	component := templates.Tasks(tasks, files)
	component.Render(r.Context(), w)
}

// handleFilesList обрабатывает запрос на получение списка файлов
func (s *Server) handleFilesList(w http.ResponseWriter, r *http.Request) {
	files, err := s.fileManager.ListMarkFiles()
	if err != nil {
		http.Error(w, "Ошибка при получении списка файлов: "+err.Error(), http.StatusInternalServerError)
		return
	}

	component := templates.FilesList(files)
	component.Render(r.Context(), w)
}

func (s *Server) handleCreateTask(w http.ResponseWriter, r *http.Request) {
	fmt.Println(1)
	filePath := r.URL.Query().Get("file")
	log.Printf("Получен запрос на создание задания из файла: %s", filePath)

	if filePath == "" {
		log.Println("Ошибка: не указан путь к файлу")
		http.Error(w, "Не указан путь к файлу", http.StatusBadRequest)
		return
	}

	// Проверяем существование файла
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		log.Printf("Ошибка: файл не существует: %s", filePath)
		http.Error(w, "Файл не найден: "+err.Error(), http.StatusNotFound)
		return
	}

	// Парсим файл и создаем задание
	log.Printf("Начинаем парсинг файла %s", filePath)
	task, codes, err := s.fileManager.ParseMarkFile(filePath)
	if err != nil {
		log.Printf("Ошибка при парсинге файла: %v", err)
		http.Error(w, "Ошибка при парсинге файла: "+err.Error(), http.StatusInternalServerError)
		return
	}
	log.Printf("Файл успешно разобран, найдено %d кодов", len(codes))

	// Сохраняем задание в базе данных
	log.Printf("Сохраняем задание в БД: %s", task.ID)
	if err := s.db.SaveTask(task); err != nil {
		log.Printf("Ошибка при сохранении задания: %v", err)
		http.Error(w, "Ошибка при сохранении задания: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Сохраняем коды в базе данных
	log.Printf("Сохраняем %d кодов в БД", len(codes))
	if err := s.db.SaveCodes(codes); err != nil {
		log.Printf("Ошибка при сохранении кодов: %v", err)
		http.Error(w, "Ошибка при сохранении кодов: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Архивируем файл
	archivePath, err := s.fileManager.ArchiveFile(filePath)
	if err != nil {
		log.Printf("Предупреждение: не удалось архивировать файл: %v", err)
		// Продолжаем выполнение, даже если архивация не удалась
	} else {
		// Обновляем путь к файлу в задании
		task.FilePath = archivePath
		if err := s.db.UpdateTask(task); err != nil {
			log.Printf("Ошибка при обновлении пути к файлу в задании: %v", err)
		}
	}

	log.Printf("Задание успешно создано с ID: %s", task.ID)

	// Перенаправляем на страницу задания
	http.Redirect(w, r, "/tasks/"+task.ID, http.StatusSeeOther)
}

// handleTasksWithID обрабатывает запросы к конкретному заданию
func (s *Server) handleTasksWithID(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/tasks/")
	parts := strings.Split(path, "/")

	if len(parts) == 0 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}

	taskID := parts[0]

	// Если это запрос на запуск задания
	if len(parts) == 2 && parts[1] == "start" && r.Method == http.MethodPost {
		s.handleStartTask(w, r, taskID)
		return
	}

	// Получаем задание
	task, err := s.db.GetTaskByID(taskID)
	if err != nil {
		http.Error(w, "Ошибка при получении задания: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Получаем коды
	codes, err := s.db.GetCodesByTaskID(taskID)
	if err != nil {
		http.Error(w, "Ошибка при получении кодов: "+err.Error(), http.StatusInternalServerError)
		return
	}

	component := templates.TaskDetails(task, codes)
	component.Render(r.Context(), w)
}

// handleStartTask обрабатывает запрос на запуск задания
func (s *Server) handleStartTask(w http.ResponseWriter, r *http.Request, taskID string) {
	// Устанавливаем задание как активное
	if err := s.db.SetActiveTask(taskID); err != nil {
		http.Error(w, "Ошибка при запуске задания: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Перенаправляем на страницу активного задания
	http.Redirect(w, r, "/active", http.StatusSeeOther)
}

// handleActiveTask обрабатывает запрос на страницу активного задания
func (s *Server) handleActiveTask(w http.ResponseWriter, r *http.Request) {
	// Получаем ID активного задания
	activeTaskID, err := s.db.GetActiveTask()
	if err != nil {
		http.Error(w, "Ошибка при получении активного задания: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Если нет активного задания
	if activeTaskID == "" {
		component := templates.ActiveTask(nil, 0)
		component.Render(r.Context(), w)
		return
	}

	// Получаем задание
	task, err := s.db.GetTaskByID(activeTaskID)
	if err != nil {
		http.Error(w, "Ошибка при получении задания: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Получаем количество отсканированных кодов
	codes, err := s.db.GetCodesByTaskID(activeTaskID)
	if err != nil {
		http.Error(w, "Ошибка при получении кодов: "+err.Error(), http.StatusInternalServerError)
		return
	}

	scannedCount := 0
	for _, code := range codes {
		if code.Status == models.CodeStatusScanned {
			scannedCount++
		}
	}

	component := templates.ActiveTask(task, scannedCount)
	component.Render(r.Context(), w)
}

// handleScannerStatus обрабатывает запрос на получение статуса сканера
func (s *Server) handleScannerStatus(w http.ResponseWriter, r *http.Request) {
	isRunning := s.scannerManager.IsRunning()
	component := templates.ScannerStatus(isRunning)
	component.Render(r.Context(), w)
}

// handleLastScan обрабатывает запрос на получение последнего сканирования
func (s *Server) handleLastScan(w http.ResponseWriter, r *http.Request) {
	lastScan := s.scannerManager.GetLastScan()

	if lastScan == nil {
		component := templates.LastScan("", "", "")
		component.Render(r.Context(), w)
		return
	}

	component := templates.LastScan(
		lastScan.Code,
		lastScan.Status,
		lastScan.Timestamp.Format("2006-01-02 15:04:05"),
	)
	component.Render(r.Context(), w)
}

// handleStartScanning обрабатывает запрос на запуск сканирования
func (s *Server) handleStartScanning(w http.ResponseWriter, r *http.Request) {
	if err := s.scannerManager.Start(); err != nil {
		http.Error(w, "Ошибка при запуске сканирования: "+err.Error(), http.StatusInternalServerError)
		return
	}

	component := templates.ScannerStatus(true)
	component.Render(r.Context(), w)
}

// handleStopScanning обрабатывает запрос на остановку сканирования
func (s *Server) handleStopScanning(w http.ResponseWriter, r *http.Request) {
	if err := s.scannerManager.Stop(); err != nil {
		http.Error(w, "Ошибка при остановке сканирования: "+err.Error(), http.StatusInternalServerError)
		return
	}

	component := templates.ScannerStatus(false)
	component.Render(r.Context(), w)
}

// handleCompleteTask обрабатывает запрос на завершение задания
func (s *Server) handleCompleteTask(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Метод не поддерживается", http.StatusMethodNotAllowed)
		return
	}

	// Получаем ID активного задания
	activeTaskID, err := s.db.GetActiveTask()
	if err != nil {
		http.Error(w, "Ошибка при получении активного задания: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Если нет активного задания
	if activeTaskID == "" {
		http.Error(w, "Нет активного задания", http.StatusBadRequest)
		return
	}

	// Останавливаем сканирование
	if s.scannerManager.IsRunning() {
		if err := s.scannerManager.Stop(); err != nil {
			log.Printf("Ошибка при остановке сканирования: %v", err)
		}
	}

	// Получаем задание
	task, err := s.db.GetTaskByID(activeTaskID)
	if err != nil {
		http.Error(w, "Ошибка при получении задания: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Получаем коды
	codes, err := s.db.GetCodesByTaskID(activeTaskID)
	if err != nil {
		http.Error(w, "Ошибка при получении кодов: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Генерируем файл с результатами
	outPath, err := s.fileManager.GenerateSerializationFile(task, codes)
	if err != nil {
		http.Error(w, "Ошибка при создании файла с результатами: "+err.Error(), http.StatusInternalServerError)
		return
	}

	log.Printf("Создан файл с результатами: %s", outPath)

	// Обновляем статус задания
	task.Status = models.StatusCompleted
	if err := s.db.UpdateTask(task); err != nil {
		http.Error(w, "Ошибка при обновлении задания: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Удаляем активное задание
	if err := s.db.ClearActiveTask(); err != nil {
		log.Printf("Ошибка при удалении активного задания: %v", err)
	}

	// Перенаправляем на страницу заданий
	http.Redirect(w, r, "/tasks", http.StatusSeeOther)
}
