// internal/web/handlers.go
package web

import (
	"ezline/internal/models"
	"ezline/internal/types"
	"ezline/templates"
	"log"
	"net/http"
	"os"
	"strconv"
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
func (s *Server) handleAggregationTasks(w http.ResponseWriter, r *http.Request) {
	// При POST запросе создаем новое задание
	if r.Method == http.MethodPost {
		s.handleCreateAggregationTask(w, r)
		return
	}

	// Получаем список заданий агрегации
	tasks, err := s.db.GetAllAggregationTasks()
	if err != nil {
		http.Error(w, "Ошибка при получении списка заданий агрегации: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Получаем список файлов агрегации
	files, err := s.fileManager.ListAggregationFiles()
	if err != nil {
		http.Error(w, "Ошибка при получении списка файлов агрегации: "+err.Error(), http.StatusInternalServerError)
		return
	}

	component := templates.AggregationTasks(tasks, files)
	component.Render(r.Context(), w)
}

// handleFilesList обрабатывает запрос на получение списка файлов
func (s *Server) handleAggregationFilesList(w http.ResponseWriter, r *http.Request) {
	files, err := s.fileManager.ListAggregationFiles()
	if err != nil {
		http.Error(w, "Ошибка при получении списка файлов агрегации: "+err.Error(), http.StatusInternalServerError)
		return
	}

	component := templates.FilesList(files)
	component.Render(r.Context(), w)
}

func (s *Server) handleCreateAggregationTask(w http.ResponseWriter, r *http.Request) {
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

	// Парсим файл и создаем задание агрегации
	log.Printf("Начинаем парсинг файла агрегации %s", filePath)
	task, _, err := s.fileManager.ParseAggregationFile(filePath)
	if err != nil {
		log.Printf("Ошибка при парсинге файла агрегации: %v", err)
		http.Error(w, "Ошибка при парсинге файла агрегации: "+err.Error(), http.StatusInternalServerError)
		return
	}
	log.Printf("Файл агрегации успешно разобран")

	// Сохраняем задание агрегации в базе данных
	log.Printf("Сохраняем задание агрегации в БД: %s", task.ID)
	if err := s.db.SaveAggregationTask(task); err != nil {
		log.Printf("Ошибка при сохранении задания агрегации: %v", err)
		http.Error(w, "Ошибка при сохранении задания агрегации: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// MVP: Сразу делаем задание активным
	if err := s.db.SetActiveAggregationTask(task.ID); err != nil {
		log.Printf("Ошибка при установке активного задания агрегации: %v", err)
		http.Error(w, "Ошибка при установке активного задания агрегации: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Архивируем файл
	_, err = s.fileManager.ArchiveFile(filePath)
	if err != nil {
		log.Printf("Предупреждение: не удалось архивировать файл: %v", err)
		// Продолжаем выполнение, даже если архивация не удалась
	} else {
		log.Printf("Файл успешно архивирован")
	}

	log.Printf("Задание успешно создано и активировано с ID: %s", task.ID)

	// Перенаправляем на страницу активного задания
	http.Redirect(w, r, "/active", http.StatusSeeOther)
}

// handleTasksWithID обрабатывает запросы к конкретному заданию
func (s *Server) handleAggregationTasksWithID(w http.ResponseWriter, r *http.Request) {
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

	// MVP: Пока не показываем коды, передаем пустой массив
	// TODO: Заменить на получение products когда будет готово
	component := templates.TaskDetails(task, []*models.Code{})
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
func (s *Server) handleActiveAggregationTask(w http.ResponseWriter, r *http.Request) {
	// Получаем ID активной задачи агрегации
	activeTaskID, err := s.db.GetActiveAggregationTask()
	if err != nil {
		http.Error(w, "Ошибка при получении активной задачи агрегации: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Если нет активной задачи агрегации
	if activeTaskID == "" {
		component := templates.ActiveAggregationTask(nil, 0)
		component.Render(r.Context(), w)
		return
	}

	// Получаем задачу агрегации
	task, err := s.db.GetAggregationTaskByID(activeTaskID)
	if err != nil {
		http.Error(w, "Ошибка при получении задачи агрегации: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Используем уже подсчитанное значение из базы данных
	component := templates.ActiveAggregationTask(task, task.L00Processed)
	component.Render(r.Context(), w)
}

// handleAggregationStatus обрабатывает запрос на получение статуса агрегации
func (s *Server) handleAggregationStatus(w http.ResponseWriter, r *http.Request) {
	isRunning := s.aggregationManager.IsRunning()
	component := templates.ScannerStatus(isRunning)
	component.Render(r.Context(), w)
}

// handleProgressBar обрабатывает запрос на получение прогресс-бара
func (s *Server) handleAggregationProgressBar(w http.ResponseWriter, r *http.Request) {
	// Получаем ID активной задачи агрегации
	activeTaskID, err := s.db.GetActiveAggregationTask()
	if err != nil {
		http.Error(w, "Ошибка при получении активной задачи агрегации: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Если нет активной задачи агрегации
	if activeTaskID == "" {
		component := templates.ProgressBar(0, 0)
		component.Render(r.Context(), w)
		return
	}

	// Получаем задачу агрегации
	task, err := s.db.GetAggregationTaskByID(activeTaskID)
	if err != nil {
		http.Error(w, "Ошибка при получении задачи агрегации: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Используем уже подсчитанное значение из базы данных
	component := templates.AggregationProgressBar(task.L00All, task.L00Processed)
	component.Render(r.Context(), w)
}

// handleAggregationButton обрабатывает запрос на получение кнопки агрегации
func (s *Server) handleAggregationButton(w http.ResponseWriter, r *http.Request) {
	isRunning := s.aggregationManager.IsRunning()
	component := templates.ScannerButton(isRunning)
	component.Render(r.Context(), w)
}

// handleLastScan обрабатывает запрос на получение последнего сканирования
func (s *Server) handleLastAggregationScan(w http.ResponseWriter, r *http.Request) {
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

// handleRejectedCodes обрабатывает запрос на получение проблемных кодов
func (s *Server) handleRejectedCodes(w http.ResponseWriter, r *http.Request) {
	rejectedCodes := s.scannerManager.GetRejectedCodes()

	// Преобразуем в формат для шаблона
	templateData := make([]types.RejectedCodeData, len(rejectedCodes))
	for i, rejected := range rejectedCodes {
		templateData[i] = types.RejectedCodeData{
			Code:      rejected.Code,
			Reason:    rejected.Reason,
			Status:    rejected.Status,
			Timestamp: rejected.Timestamp.Format("15:04:05"),
		}
	}

	component := templates.RejectedCodes(templateData)
	component.Render(r.Context(), w)
}

// handleStartScanning обрабатывает запрос на запуск сканирования
func (s *Server) handleStartAggregation(w http.ResponseWriter, r *http.Request) {
	if err := s.aggregationManager.Start(); err != nil {
		http.Error(w, "Ошибка при запуске агрегации: "+err.Error(), http.StatusInternalServerError)
		return
	}

	component := templates.ScannerButton(true)
	component.Render(r.Context(), w)
}

// handleStopAggregation обрабатывает запрос на остановку агрегации
func (s *Server) handleStopAggregation(w http.ResponseWriter, r *http.Request) {
	if err := s.aggregationManager.Stop(); err != nil {
		http.Error(w, "Ошибка при остановке агрегации: "+err.Error(), http.StatusInternalServerError)
		return
	}

	component := templates.ScannerButton(false)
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

// handleCompleteAggregationTask обрабатывает запрос на завершение задания агрегации
func (s *Server) handleCompleteAggregationTask(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Метод не поддерживается", http.StatusMethodNotAllowed)
		return
	}

	// Получаем ID активной задачи агрегации
	activeTaskID, err := s.db.GetActiveAggregationTask()
	if err != nil {
		http.Error(w, "Ошибка при получении активной задачи агрегации: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Если нет активной задачи агрегации
	if activeTaskID == "" {
		http.Error(w, "Нет активной задачи агрегации", http.StatusBadRequest)
		return
	}

	// Останавливаем агрегацию (если есть AggregationManager)
	// TODO: Добавить AggregationManager в Server когда он будет интегрирован
	// if s.aggregationManager != nil && s.aggregationManager.IsRunning() {
	// 	if err := s.aggregationManager.Stop(); err != nil {
	// 		log.Printf("Ошибка при остановке агрегации: %v", err)
	// 	}
	// }

	// Получаем задачу агрегации
	task, err := s.db.GetAggregationTaskByID(activeTaskID)
	if err != nil {
		http.Error(w, "Ошибка при получении задачи агрегации: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Генерируем файлы результатов агрегации
	var outputPaths []string

	// Генерируем файл L01 (всегда нужен)
	l01Path, err := s.fileManager.GenerateAggregationL01OutputFile(s.db, activeTaskID)
	if err != nil {
		log.Printf("Ошибка при создании файла L01: %v", err)
		// Не прерываем выполнение, возможно L02 получится создать
	} else {
		outputPaths = append(outputPaths, l01Path)
		log.Printf("Создан файл результатов L01: %s", l01Path)
	}

	// Генерируем файл L02 (для полной агрегации)
	if task.Level == "full" {
		l02Path, err := s.fileManager.GenerateAggregationL02OutputFile(s.db, activeTaskID)
		if err != nil {
			log.Printf("Ошибка при создании файла L02: %v", err)
			// Не критично, L01 может быть достаточно
		} else {
			outputPaths = append(outputPaths, l02Path)
			log.Printf("Создан файл результатов L02: %s", l02Path)
		}
	}

	// Проверяем что хотя бы один файл создан
	if len(outputPaths) == 0 {
		http.Error(w, "Не удалось создать ни одного файла результатов", http.StatusInternalServerError)
		return
	}

	// Обновляем статус задачи агрегации
	task.Status = "completed"
	if err := s.db.UpdateAggregationTask(task); err != nil {
		http.Error(w, "Ошибка при обновлении задачи агрегации: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Удаляем активную задачу агрегации
	if err := s.db.ClearActiveAggregationTask(); err != nil {
		log.Printf("Ошибка при удалении активной задачи агрегации: %v", err)
	}

	log.Printf("Задача агрегации завершена. Создано файлов: %d", len(outputPaths))

	// Перенаправляем на страницу заданий агрегации
	http.Redirect(w, r, "/aggregation-tasks", http.StatusSeeOther)
}

// handleSettingsPage обрабатывает запрос на страницу настроек
func (s *Server) handleSettingsPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Метод не разрешен", http.StatusMethodNotAllowed)
		return
	}

	currentSettings := s.settingsManager.Get()
	component := templates.Settings(currentSettings) // Используем существующий шаблон Settings
	err := component.Render(r.Context(), w)
	if err != nil {
		s.logger.Errorf("Ошибка при рендеринге шаблона настроек: %v", err)
		http.Error(w, "Ошибка отображения страницы", http.StatusInternalServerError)
	}
}

// handleSettingsUpdate обрабатывает запрос на обновление настроек
func (s *Server) handleSettingsUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Метод не разрешен", http.StatusMethodNotAllowed)
		return
	}

	if err := r.ParseForm(); err != nil {
		s.logger.Errorf("Ошибка парсинга формы настроек: %v", err)
		http.Error(w, "Некорректный запрос", http.StatusBadRequest)
		return
	}

	// Получаем текущие настройки, чтобы обновить их, а не создавать новые с нуля
	// Это важно, так как в форме могут быть не все поля модели Settings (например, ID, UpdatedAt)
	updatedSettings := s.settingsManager.Get()

	delayStr := r.FormValue("delay_before_reject")
	durationStr := r.FormValue("reject_duration")
	intervalStr := r.FormValue("scan_interval")

	// Конвертируем и валидируем значения
	// DelayBeforeReject
	if delay, err := strconv.Atoi(delayStr); err == nil {
		updatedSettings.DelayBeforeReject = delay
	} else {
		s.logger.Errorf("Некорректное значение для delay_before_reject: %s", delayStr)
		http.Error(w, "Некорректное значение для 'Задержка перед отбраковкой'", http.StatusBadRequest)
		return
	}

	// RejectDuration
	if duration, err := strconv.Atoi(durationStr); err == nil {
		updatedSettings.RejectDuration = duration
	} else {
		s.logger.Errorf("Некорректное значение для reject_duration: %s", durationStr)
		http.Error(w, "Некорректное значение для 'Длительность отбраковки'", http.StatusBadRequest)
		return
	}

	// ScanInterval
	if interval, err := strconv.Atoi(intervalStr); err == nil {
		updatedSettings.ScanInterval = interval
	} else {
		s.logger.Errorf("Некорректное значение для scan_interval: %s", intervalStr)
		http.Error(w, "Некорректное значение для 'Интервал сканирования'", http.StatusBadRequest)
		return
	}

	// ID и UpdatedAt не должны меняться напрямую из формы,
	// UpdatedAt обновится в settingsManager.Update()

	if err := s.settingsManager.Update(updatedSettings); err != nil {
		s.logger.Errorf("Ошибка при обновлении настроек: %v", err)
		http.Error(w, "Ошибка сохранения настроек", http.StatusInternalServerError)
		return
	}

	s.logger.Info("Настройки успешно обновлены")
	// Так как hx-swap="none", просто возвращаем успешный статус.
	// Клиент сам обновит сообщение через hx-on::after-request
	w.WriteHeader(http.StatusOK)
}
