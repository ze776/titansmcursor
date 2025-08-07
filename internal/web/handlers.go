// internal/web/handlers.go
package web

import (
	"encoding/json"
	"ezline/internal/models"
	"ezline/internal/types"
	"ezline/templates"
	"fmt"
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

// handleAggregationTasks обрабатывает запрос на страницу со списком заданий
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

	component := templates.AggregationTasks(tasks)
	component.Render(r.Context(), w)
}

// handleFilesPage обрабатывает запрос на страницу файлов
func (s *Server) handleFilesPage(w http.ResponseWriter, r *http.Request) {
	filesMetadata, err := s.fileManager.ListAggregationFilesWithMetadata()
	if err != nil {
		http.Error(w, "Ошибка при получении списка файлов агрегации: "+err.Error(), http.StatusInternalServerError)
		return
	}

	component := templates.Files(filesMetadata)
	component.Render(r.Context(), w)
}

// handleAggregationFilesList обрабатывает запрос на получение списка файлов
func (s *Server) handleAggregationFilesList(w http.ResponseWriter, r *http.Request) {
	filesMetadata, err := s.fileManager.ListAggregationFilesWithMetadata()
	if err != nil {
		http.Error(w, "Ошибка при получении списка файлов агрегации: "+err.Error(), http.StatusInternalServerError)
		return
	}

	component := templates.AggregationFilesList(filesMetadata)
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

	// Обрабатываем файл агрегации полностью (парсинг + сохранение в БД)
	log.Printf("Начинаем обработку файла агрегации %s", filePath)
	taskID, codesCount, err := s.fileManager.ProcessAggregationFileToDatabase(filePath, s.db)
	if err != nil {
		log.Printf("Ошибка при обработке файла агрегации: %v", err)
		http.Error(w, "Ошибка при обработке файла агрегации: "+err.Error(), http.StatusInternalServerError)
		return
	}
	log.Printf("Файл агрегации успешно обработан. TaskID: %s, кодов: %d", taskID, codesCount)

	// MVP: Сразу делаем задание активным
	if err := s.db.SetActiveAggregationTask(taskID); err != nil {
		log.Printf("Ошибка при установке активного задания агрегации: %v", err)
		http.Error(w, "Ошибка при установке активного задания агрегации: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Устанавливаем активную задачу в AggregationManager
	s.aggregationManager.SetTaskID(taskID)

	log.Printf("Задание успешно создано и активировано с ID: %s", taskID)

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

// handleLastScan обрабатывает запрос на получение последнего сканирования агрегации
func (s *Server) handleLastAggregationScan(w http.ResponseWriter, r *http.Request) {
	// TODO: Получать последнее сканирование из AggregationManager
	// Пока возвращаем пустую заглушку
	component := templates.LastScan("", "", "")
	component.Render(r.Context(), w)
}

// handleRejectedCodes обрабатывает запрос на получение проблемных кодов агрегации
func (s *Server) handleRejectedCodes(w http.ResponseWriter, r *http.Request) {
	// TODO: Получать проблемные коды из AggregationManager
	// Пока возвращаем пустой список
	templateData := make([]types.RejectedCodeData, 0)
	component := templates.RejectedCodes(templateData)
	component.Render(r.Context(), w)
}

// handleAggregationStats обрабатывает запрос на получение статистики агрегации
func (s *Server) handleAggregationStats(w http.ResponseWriter, r *http.Request) {
	// Получаем ID активной задачи агрегации
	activeTaskID, err := s.db.GetActiveAggregationTask()
	if err != nil {
		http.Error(w, "Ошибка при получении активной задачи агрегации: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Если нет активной задачи агрегации
	if activeTaskID == "" {
		component := templates.AggregationStats(nil)
		component.Render(r.Context(), w)
		return
	}

	// Получаем актуальную задачу агрегации из БД
	task, err := s.db.GetAggregationTaskByID(activeTaskID)
	if err != nil {
		http.Error(w, "Ошибка при получении задачи агрегации: "+err.Error(), http.StatusInternalServerError)
		return
	}

	component := templates.AggregationStats(task)
	component.Render(r.Context(), w)
}

// handleAggregationCheckCode обрабатывает проверку кода в рамках активной задачи агрегации
func (s *Server) handleAggregationCheckCode(w http.ResponseWriter, r *http.Request) {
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
	if activeTaskID == "" {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("<div class=\"text-red-600\">Нет активной задачи агрегации</div>"))
		return
	}

	// Парсим форму
	if err := r.ParseForm(); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte("<div class=\"text-red-600\">Неверный формат запроса</div>"))
		return
	}
	raw := strings.TrimSpace(r.FormValue("code"))
	// Нормализация: вырезаем GS (ASCII 29) и пробелы
	normalized := strings.ReplaceAll(raw, "\x1d", "")
	normalized = strings.ReplaceAll(normalized, " ", "")

	if normalized == "" {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("<div class=\"text-red-600\">Введите код</div>"))
		return
	}

	// Ищем код среди L00 текущей задачи
	codes, err := s.db.GetAggregationCodesByValue(activeTaskID, []string{normalized})
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("<div class=\"text-red-600\">Ошибка БД при проверке кода</div>"))
		return
	}

	if len(codes) == 0 {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("<div class=\"text-gray-700\">Код не принадлежит текущему заданию</div>"))
		return
	}

	// Если нашли несколько, берем первый (в норме уникально)
	c := codes[0]
	// Подсветка по статусу
	switch c.Status {
	case models.AggregationCodeStatusUsed:
		w.Write([]byte("<div class=\"text-green-600\">Код найден: уже использован (сканирован)</div>"))
		return
	case models.AggregationCodeStatusPending:
		w.Write([]byte("<div class=\"text-orange-600\">Код найден: еще не сканирован</div>"))
		return
	case models.AggregationCodeStatusDestroyed:
		w.Write([]byte("<div class=\"text-red-600\">Код найден: агрегат разрушен</div>"))
		return
	default:
		w.Write([]byte("<div class=\"text-gray-700\">Код найден: статус " + c.Status + "</div>"))
		return
	}
}

// handleReprintLastLabel обрабатывает запрос на повторную печать последней этикетки
func (s *Server) handleReprintLastLabel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Метод не поддерживается", http.StatusMethodNotAllowed)
		return
	}

	// Выполняем повторную печать
	if err := s.aggregationManager.ReprintLastLabel(); err != nil {
		log.Printf("Ошибка повторной печати: %v", err)
		http.Error(w, "Ошибка повторной печати: "+err.Error(), http.StatusInternalServerError)
		return
	}

	log.Printf("Повторная печать последней этикетки выполнена успешно")

	// Возвращаем обновленную кнопку
	labelType, code, hasLabel := s.aggregationManager.GetLastPrintedLabelInfo()
	component := templates.ReprintButton(hasLabel, labelType, code)
	component.Render(r.Context(), w)
}

// handleReprintButton обрабатывает запрос на получение кнопки повторной печати
func (s *Server) handleReprintButton(w http.ResponseWriter, r *http.Request) {
	labelType, code, hasLabel := s.aggregationManager.GetLastPrintedLabelInfo()
	component := templates.ReprintButton(hasLabel, labelType, code)
	component.Render(r.Context(), w)
}

// handleReprintByL00Code обрабатывает запрос на печать этикетки L01 по L00 коду
func (s *Server) handleReprintByL00Code(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Метод не поддерживается", http.StatusMethodNotAllowed)
		return
	}

	// Структура для получения данных из JSON
	var requestData struct {
		L00Code string `json:"l00Code"`
	}

	// Определяем тип контента и парсим соответственно
	contentType := r.Header.Get("Content-Type")
	if strings.Contains(contentType, "application/json") {
		// Парсим JSON
		decoder := json.NewDecoder(r.Body)
		if err := decoder.Decode(&requestData); err != nil {
			log.Printf("Ошибка парсинга JSON: %v", err)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`{"success": false, "error": "Неверный формат JSON"}`))
			return
		}
	} else {
		// Парсим form data
		if err := r.ParseForm(); err != nil {
			log.Printf("Ошибка парсинга form: %v", err)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`{"success": false, "error": "Неверный формат запроса"}`))
			return
		}
		requestData.L00Code = r.FormValue("l00Code")
	}

	// Валидация входных данных
	if requestData.L00Code == "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"success": false, "error": "L00 код не указан"}`))
		return
	}

	log.Printf("Запрос на печать этикетки L01 по L00 коду: %s", requestData.L00Code)

	// Выполняем печать по L00 коду
	if err := s.aggregationManager.ReprintByL00Code(requestData.L00Code); err != nil {
		log.Printf("Ошибка печати по L00 коду '%s': %v", requestData.L00Code, err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)

		// Возвращаем понятную ошибку
		errorMsg := err.Error()
		if strings.Contains(errorMsg, "не найден") {
			errorMsg = "L00 код не найден в базе данных"
		} else if strings.Contains(errorMsg, "не привязан") {
			errorMsg = "L00 код не привязан к L01"
		}

		w.Write([]byte(fmt.Sprintf(`{"success": false, "error": "%s"}`, errorMsg)))
		return
	}

	log.Printf("Печать этикетки L01 по L00 коду '%s' успешна", requestData.L00Code)

	// Получаем информацию о напечатанной этикетке
	labelType, l01Code, _ := s.aggregationManager.GetLastPrintedLabelInfo()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(fmt.Sprintf(`{"success": true, "l01Code": "%s", "labelType": "%s"}`, l01Code, labelType)))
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

	// Останавливаем агрегацию если она запущена
	if s.aggregationManager != nil && s.aggregationManager.IsRunning() {
		if err := s.aggregationManager.Stop(); err != nil {
			log.Printf("Ошибка при остановке агрегации: %v", err)
		}
	}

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

	// Если нет файлов результатов, это нормально (не было отсканировано кодов)
	if len(outputPaths) == 0 {
		log.Printf("Задание завершается без файлов результатов (не было отсканировано кодов)")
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

	// Перенаправляем на страницу заданий
	http.Redirect(w, r, "/tasks", http.StatusSeeOther)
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

// handlePartialBoxesToggle переключает режим неполных коробов
func (s *Server) handlePartialBoxesToggle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Только POST метод", http.StatusMethodNotAllowed)
		return
	}

	// Получаем текущее состояние
	currentState := s.aggregationManager.GetAllowPartialBoxes()

	// Переключаем состояние
	newState := !currentState
	s.aggregationManager.SetAllowPartialBoxes(newState)

	// Возвращаем статус
	w.Header().Set("Content-Type", "application/json")
	response := map[string]interface{}{
		"success": true,
		"enabled": newState,
		"message": fmt.Sprintf("Режим неполных коробов %s", map[bool]string{true: "включен", false: "выключен"}[newState]),
	}

	if err := json.NewEncoder(w).Encode(response); err != nil {
		s.logger.Errorf("Ошибка кодирования JSON: %v", err)
		http.Error(w, "Ошибка кодирования ответа", http.StatusInternalServerError)
		return
	}
}

// handlePartialBoxesStatus возвращает текущий статус режима неполных коробов
func (s *Server) handlePartialBoxesStatus(w http.ResponseWriter, r *http.Request) {
	enabled := s.aggregationManager.GetAllowPartialBoxes()

	// Возвращаем HTML для кнопки
	statusText := "ВЫКЛЮЧЕН"
	statusClass := "bg-gray-500"
	buttonText := "Включить неполные коробы"

	if enabled {
		statusText = "ВКЛЮЧЕН"
		statusClass = "bg-green-500"
		buttonText = "Выключить неполные коробы"
	}

	html := fmt.Sprintf(`
		<div class="flex items-center space-x-4">
			<div class="flex items-center space-x-2">
				<span class="text-sm font-medium">Режим неполных коробов:</span>
				<span class="px-2 py-1 text-xs text-white rounded %s">%s</span>
			</div>
			<button 
				onclick="togglePartialBoxes()"
				class="bg-blue-600 text-white px-3 py-1 text-sm rounded hover:bg-blue-700"
			>
				%s
			</button>
		</div>
	`, statusClass, statusText, buttonText)

	w.Header().Set("Content-Type", "text/html")
	w.Write([]byte(html))
}
