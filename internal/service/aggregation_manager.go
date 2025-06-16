package service

import (
	"context"
	"ezline/internal/db"
	"ezline/internal/devices"
	"ezline/internal/logger"
	"ezline/internal/models"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

// AggregationManager управляет процессом агрегации
type AggregationManager struct {
	db          *db.Database
	camera      *devices.Camera
	printer     *devices.NetworkPrinter
	running     bool
	mu          sync.Mutex
	cancelFunc  context.CancelFunc
	noReadValue string
	logger      logger.Logger

	// Дополнительные поля для агрегации
	currentTaskID string
	currentTask   *models.AggregationTask
	ticker        *time.Ticker

	// Защита от повторной печати
	processedCodes map[string]bool // Уже обработанные коды

	// Резервирование кода L01
	reservedL01Code *models.AggregationCode // Зарезервированный код L01 для текущего цикла

	// Резервирование кода L02 (паллета)
	reservedL02Code *models.AggregationCode // Зарезервированный код L02 для текущей паллеты
	l01CountInL02   int                     // Количество коробок L01 в текущей паллете L02

	// Последняя напечатанная этикетка (для повторной печати)
	lastPrintedLabel     string // Содержимое последней этикетки (готовая для принтера)
	lastPrintedLabelType string // Тип последней этикетки: "L01" или "L02"
	lastPrintedCode      string // Код последней этикетки
}

// NewAggregationManager создает новый менеджер агрегации
func NewAggregationManager(
	database *db.Database,
	cameraAddress string,
	cameraScanCommand string,
	cameraAnswerNoRead string,
	printerAddress string,
	log logger.Logger,
) *AggregationManager {
	camera := devices.NewCamera(cameraAddress, cameraScanCommand)
	printer := devices.NewNetworkPrinter(printerAddress)

	return &AggregationManager{
		db:             database,
		camera:         camera,
		printer:        printer,
		running:        false,
		noReadValue:    cameraAnswerNoRead,
		logger:         log.WithFields(logger.Field{Key: "component", Value: "aggregation"}),
		processedCodes: make(map[string]bool), // Инициализируем карту обработанных кодов
	}
}

// SetTaskID устанавливает ID задачи для агрегации
func (m *AggregationManager) SetTaskID(taskID string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.currentTaskID = taskID
	m.currentTask = nil // Сбрасываем кэш задачи

	// Очищаем обработанные коды при смене задачи
	m.clearProcessedCodes()

	// Очищаем зарезервированный код при смене задачи
	m.releaseReservedL01Code()
	m.releaseReservedL02Code()

	m.logger.Infof("Установлен ID задачи агрегации: %s", taskID)
}

// GetCurrentTask возвращает текущую задачу агрегации
func (m *AggregationManager) GetCurrentTask() *models.AggregationTask {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.currentTask
}

// Start запускает процесс агрегации
func (m *AggregationManager) Start() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.running {
		return nil // Уже запущен
	}

	// Проверяем, установлен ли ID задачи
	if m.currentTaskID == "" {
		// TODO: Искать активные задачи агрегации в БД
		m.logger.Warn("ID задачи не установлен. Используйте SetTaskID() или обработайте файл агрегации")
		return fmt.Errorf("не установлен ID задачи агрегации")
	}

	// Загружаем задачу из БД
	if err := m.loadCurrentTask(); err != nil {
		return fmt.Errorf("ошибка загрузки задачи агрегации: %v", err)
	}

	if m.currentTask == nil {
		return fmt.Errorf("задача агрегации не найдена: %s", m.currentTaskID)
	}

	// Подключаемся к камере
	if err := m.camera.Connect(); err != nil {
		return err
	}

	// Подключаемся к принтеру
	if err := m.printer.Connect(); err != nil {
		m.logger.Warnf("Не удалось подключиться к принтеру: %v", err)
		// Продолжаем работу без принтера
	} else {
		m.logger.Info("Принтер подключен успешно")
	}

	// Создаем контекст с возможностью отмены
	ctx, cancel := context.WithCancel(context.Background())
	m.cancelFunc = cancel

	// Запускаем процесс агрегации в отдельной горутине
	go m.scanLoop(ctx)

	m.logger.Info("Агрегация запущена")
	m.running = true
	return nil
}

// Stop останавливает процесс агрегации
func (m *AggregationManager) Stop() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.running {
		return nil // Уже остановлен
	}

	// Останавливаем тикер
	if m.ticker != nil {
		m.ticker.Stop()
		m.ticker = nil
	}

	// Отключаемся от камеры
	if m.camera != nil {
		m.camera.Disconnect()
	}

	// Отключаемся от принтера
	if m.printer != nil {
		m.printer.Close()
	}

	// Отменяем контекст
	if m.cancelFunc != nil {
		m.cancelFunc()
		m.cancelFunc = nil
	}

	// Освобождаем зарезервированный код при остановке
	m.releaseReservedL01Code()
	m.releaseReservedL02Code()

	m.running = false
	m.logger.Info("Агрегация остановлена")
	return nil
}

// IsRunning возвращает текущее состояние агрегации
func (m *AggregationManager) IsRunning() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.running
}

// scanLoop выполняет основной цикл агрегации
func (m *AggregationManager) scanLoop(ctx context.Context) {
	m.logger.Info("Запущен цикл агрегации")

	// Создаем тикер для циклического сканирования каждые 2 секунды
	m.ticker = time.NewTicker(2 * time.Second)
	defer m.ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			m.logger.Info("Цикл агрегации остановлен")
			return
		case <-m.ticker.C:
			m.performAggregationCycle()
		}
	}
}

// performAggregationCycle выполняет один цикл агрегации
func (m *AggregationManager) performAggregationCycle() {
	// 0. Резервируем код L01 для этого цикла (если еще не зарезервирован)
	if m.reservedL01Code == nil {
		if err := m.reserveL01Code(); err != nil {
			m.logger.Errorf("❌ Не удалось зарезервировать код L01: %v", err)
			return // Пропускаем цикл если нет доступных кодов
		}
	}

	// 0.1. Резервируем код L02 для паллеты (если еще не зарезервирован)
	if m.reservedL02Code == nil {
		if err := m.reserveL02Code(); err != nil {
			m.logger.Errorf("❌ Не удалось зарезервировать код L02: %v", err)
			// Продолжаем работу - L02 не критичен для L01 агрегации
		}
	}

	// 1. Сканируем коды
	result, err := m.camera.Scan()
	if err != nil {
		m.logger.Errorf("Ошибка при сканировании: %v", err)
		return
	}

	// 2. Проверяем результат
	if result == "" || result == m.noReadValue {
		return // Нет кодов для обработки
	}

	m.logger.Infof("Результат сканирования: %s", result)

	// 3. Обрабатываем результат агрегации
	codes := m.processScannedResult(result)
	if len(codes) == 0 {
		return // Нет валидных кодов
	}

	m.logger.Infof("Обработано кодов: %d -> %v", len(codes), codes)

	// 4. Проверяем логику агрегации L01
	if err := m.checkAggregationLogic(codes); err != nil {
		m.logger.Errorf("Ошибка логики агрегации: %v", err)
	}
}

// processScannedResult обрабатывает результат сканирования
func (m *AggregationManager) processScannedResult(result string) []string {
	// 1. Разбиваем результат по пробелам (коды через пробел)
	rawCodes := strings.Fields(result)

	if len(rawCodes) == 0 {
		return []string{}
	}

	m.logger.Infof("Получено кодов от сканера: %d", len(rawCodes))

	// 2. Очищаем коды от GS символов (как в ScannerManager)
	cleanCodes := make([]string, 0, len(rawCodes))
	for i, code := range rawCodes {
		// Удаляем символ GS (ASCII 29)
		cleanCode := strings.ReplaceAll(code, "\x1d", "")

		m.logger.Infof("Код %d: '%s' (длина: %d) -> '%s' (длина: %d)",
			i+1, code, len(code), cleanCode, len(cleanCode))

		// 3. Проверяем длину кода (должна быть 30 символов для DataMatrix)
		if len(cleanCode) != 37 {
			m.logger.Warnf("Пропускаем код с некорректной длиной: '%s' (длина: %d)", cleanCode, len(cleanCode))
			continue
		}

		// 4. Проверяем что код не пустой
		if cleanCode == "" {
			m.logger.Warnf("Пропускаем пустой код")
			continue
		}

		cleanCodes = append(cleanCodes, cleanCode)
	}

	m.logger.Infof("Валидных кодов после обработки: %d", len(cleanCodes))
	return cleanCodes
}

// checkAggregationLogic проверяет логику агрегации L01
func (m *AggregationManager) checkAggregationLogic(codes []string) error {
	// Проверяем что у нас есть текущая задача
	if m.currentTask == nil {
		m.logger.Warn("Нет активной задачи агрегации")
		return nil
	}

	// Проверяем, не были ли эти коды уже обработаны
	if m.areCodesAlreadyProcessed(codes) {
		m.logger.Infof("❌ Коды уже были обработаны ранее, этикетка НЕ печатается")
		return nil
	}

	// Проверяем GTIN в кодах L00
	if err := m.validateGTINInCodes(codes); err != nil {
		m.logger.Errorf("❌ Ошибка валидации GTIN: %v, этикетка НЕ печатается", err)
		return nil
	}

	expectedCount := m.currentTask.L00Per01
	actualCount := len(codes)

	m.logger.Infof("Проверка количества кодов: получено %d, ожидается %d", actualCount, expectedCount)

	// Проверяем количество кодов
	if actualCount < expectedCount {
		m.logger.Infof("❌ Недостаточно кодов: %d < %d, этикетка НЕ печатается", actualCount, expectedCount)
		return nil
	}

	if actualCount > expectedCount {
		m.logger.Infof("❌ Слишком много кодов: %d > %d, этикетка НЕ печатается", actualCount, expectedCount)
		return nil
	}

	// Точное количество - выполняем агрегацию L01
	m.logger.Infof("✅ Правильное количество кодов (%d), проверяем агрегацию L01", actualCount)
	return m.performL01Aggregation(codes)
}

// performL01Aggregation выполняет агрегацию уровня L01 (коробка)
func (m *AggregationManager) performL01Aggregation(codes []string) error {
	m.logger.Infof("🔗 Начинаем агрегацию L01 для кодов: %v", codes)

	// 1. Проверяем дубликаты кодов
	if err := m.checkForDuplicates(codes); err != nil {
		m.logger.Errorf("❌ Найдены дубликаты! Этикетка НЕ печатается: %v", err)
		return fmt.Errorf("найдены дубликаты кодов: %v", err)
	}

	// 2. Используем зарезервированный код L01
	if m.reservedL01Code == nil {
		m.logger.Error("❌ Нет зарезервированного кода L01! Этикетка НЕ печатается")
		return fmt.Errorf("нет зарезервированного кода L01")
	}

	l01Code := m.reservedL01Code
	m.logger.Infof("✅ Используем зарезервированный код L01: %s", l01Code.Code)

	// 3. Печатаем этикетку L01 (только если все проверки пройдены!)
	m.printL01Label(l01Code.Code, m.getProductName())

	// 4. Обновляем статус кода L01 на "used"
	if err := m.db.UpdateAggregationCodeStatus(l01Code.ID, models.AggregationCodeStatusUsed); err != nil {
		m.logger.Errorf("❌ Ошибка обновления статуса кода L01: %v", err)
		// Продолжаем работу, так как этикетка уже напечатана
	} else {
		m.logger.Infof("✅ Статус кода L01 обновлен на 'used': %s", l01Code.Code)
	}

	// 5. Сохраняем коды L00 в базу данных
	if err := m.saveL00Codes(codes, l01Code.ID); err != nil {
		m.logger.Errorf("❌ Ошибка сохранения кодов L00: %v", err)
		// Продолжаем работу, так как этикетка уже напечатана
	} else {
		m.logger.Infof("✅ Коды L00 сохранены в базу данных (%d кодов)", len(codes))
	}

	// 6. Сохраняем коды как обработанные (защита от повторной печати)
	m.markCodesAsProcessed(codes)

	// 7. Освобождаем зарезервированный код (он уже использован)
	m.releaseReservedL01Code()

	// 8. Привязываем L01 к L02 и проверяем лимит паллеты
	if err := m.processL02Aggregation(l01Code.ID); err != nil {
		m.logger.Errorf("❌ Ошибка обработки агрегации L02: %v", err)
		// Не критично, продолжаем работу
	}

	// 9. Обновляем прогресс задачи
	if err := m.updateTaskProgress(len(codes)); err != nil {
		m.logger.Errorf("❌ Ошибка обновления прогресса задачи: %v", err)
		// Не критично, продолжаем работу
	}

	m.logger.Infof("✅ Этикетка L01 агрегации напечатана для кода: %s", l01Code.Code)

	// TODO: В будущем добавить:
	// - Проверку кодов L00 в БД
	// - Обновление статусов кодов
	// - Привязку кодов к L01

	m.logger.Infof("✅ Агрегация L01 выполнена: %s ← %v", l01Code.Code, codes)
	return nil
}

// checkForDuplicates проверяет дубликаты в списке кодов
func (m *AggregationManager) checkForDuplicates(codes []string) error {
	seen := make(map[string]bool)
	duplicates := make([]string, 0)

	for _, code := range codes {
		if seen[code] {
			duplicates = append(duplicates, code)
		} else {
			seen[code] = true
		}
	}

	if len(duplicates) > 0 {
		return fmt.Errorf("найдены дубликаты: %v", duplicates)
	}

	m.logger.Infof("✅ Дубликатов не найдено (%d уникальных кодов)", len(codes))
	return nil
}

// printL01Label печатает этикетку L01 с данными
func (m *AggregationManager) printL01Label(l01Code, productName string) error {
	// Создаем данные для этикетки
	now := time.Now()
	productionDate := now.Format("02.01.2006")
	labelData := models.NewAggregationBoxLabelData(l01Code, productName, productionDate)

	m.logger.Infof("Подготовка к печати этикетки L01: %s", l01Code)
	m.logger.Infof("Продукт: %s", productName)
	m.logger.Infof("Дата производства: %s", productionDate)

	// Проверяем подключение к принтеру
	if m.printer == nil {
		m.logger.Error("Принтер не инициализирован")
		return nil
	}

	// Читаем шаблон этикетки
	templateData, err := os.ReadFile("templates/aggregation_box_label.tspl")
	if err != nil {
		m.logger.Errorf("Ошибка чтения шаблона этикетки: %v", err)
		return nil
	}

	template := string(templateData)
	m.logger.Infof("Шаблон этикетки загружен, размер: %d байт", len(template))

	// Заполняем шаблон данными
	filledTemplate := labelData.FillTemplate(template)
	m.logger.Infof("Шаблон заполнен данными, размер: %d байт", len(filledTemplate))

	// Отправляем на печать
	if err := m.printer.Print(filledTemplate); err != nil {
		m.logger.Errorf("Ошибка печати этикетки L01: %v", err)
		return nil
	}

	// Сохраняем последнюю напечатанную этикетку для повторной печати
	m.lastPrintedLabel = filledTemplate
	m.lastPrintedLabelType = "L01"
	m.lastPrintedCode = l01Code
	m.logger.Infof("💾 Сохранена последняя этикетка L01 для повторной печати: %s", l01Code)

	m.logger.Infof("✅ Этикетка L01 успешно отправлена на печать: %s", l01Code)
	return nil
}

// getProductName получает название продукта из текущей задачи
func (m *AggregationManager) getProductName() string {
	if m.currentTask != nil && m.currentTask.GTINName != "" {
		return m.currentTask.GTINName
	}
	return "Продукт не указан"
}

// loadCurrentTask загружает текущую задачу агрегации
func (m *AggregationManager) loadCurrentTask() error {
	if m.currentTaskID == "" {
		return nil
	}

	task, err := m.db.GetAggregationTaskByID(m.currentTaskID)
	if err != nil {
		return err
	}

	m.currentTask = task
	m.logger.Infof("Загружена задача агрегации: ID=%s, L00Per01=%d, Level=%s, Mode=%s",
		task.ID, task.L00Per01, task.Level, task.Mode)

	return nil
}

// areCodesAlreadyProcessed проверяет, были ли эти коды уже обработаны
func (m *AggregationManager) areCodesAlreadyProcessed(codes []string) bool {
	// Проверяем каждый код против уже обработанных
	for _, code := range codes {
		if m.processedCodes[code] {
			m.logger.Infof("🔍 Код '%s' уже был обработан ранее", code)
			return true
		}
	}
	return false
}

// markCodesAsProcessed сохраняет коды как обработанные
func (m *AggregationManager) markCodesAsProcessed(codes []string) {
	for _, code := range codes {
		m.processedCodes[code] = true
	}
	m.logger.Infof("🔒 Сохранено %d кодов как обработанные. Всего обработано: %d",
		len(codes), len(m.processedCodes))
}

// clearProcessedCodes очищает обработанные коды
func (m *AggregationManager) clearProcessedCodes() {
	m.processedCodes = make(map[string]bool)
}

// validateGTINInCodes проверяет GTIN в кодах L00
func (m *AggregationManager) validateGTINInCodes(codes []string) error {
	if m.currentTask == nil {
		return fmt.Errorf("нет активной задачи для проверки GTIN")
	}

	expectedGTIN := m.currentTask.GTIN
	if expectedGTIN == "" {
		m.logger.Warn("GTIN не установлен в задаче, пропускаем проверку")
		return nil
	}

	m.logger.Infof("🔍 Проверка GTIN в кодах L00. Ожидаемый GTIN: %s", expectedGTIN)

	for i, code := range codes {
		// Проверяем что код начинается с "01" + GTIN
		expectedPrefix := "01" + expectedGTIN

		if !strings.HasPrefix(code, expectedPrefix) {
			return fmt.Errorf("код %d не содержит правильный GTIN: '%s' (ожидается префикс '%s')",
				i+1, code, expectedPrefix)
		}

		m.logger.Infof("✅ Код %d: GTIN корректный - %s", i+1, code[:len(expectedPrefix)])
	}

	m.logger.Infof("✅ Все коды L00 содержат корректный GTIN (%d кодов проверено)", len(codes))
	return nil
}

// reserveL01Code резервирует код L01 для текущего цикла
func (m *AggregationManager) reserveL01Code() error {
	// Ищем коды L01 со статусом "pending"
	l01Codes, err := m.db.GetAggregationCodesByLevel(m.currentTaskID, "l_01", "pending")
	if err != nil {
		return fmt.Errorf("ошибка поиска в БД: %v", err)
	}

	if len(l01Codes) == 0 {
		return fmt.Errorf("нет доступных кодов L01 со статусом pending")
	}

	// Берем первый доступный код
	firstCode := l01Codes[0]
	m.logger.Infof("📦 Найдено кодов L01 со статусом pending: %d, выбираем: %s",
		len(l01Codes), firstCode.Code)

	m.reservedL01Code = firstCode
	return nil
}

// releaseReservedL01Code освобождает зарезервированный код L01
func (m *AggregationManager) releaseReservedL01Code() {
	m.reservedL01Code = nil
}

// saveL00Codes сохраняет коды L00 в базу данных
func (m *AggregationManager) saveL00Codes(codes []string, l01ID int) error {
	// Создаем объекты AggregationCode для каждого кода L00
	aggregationCodes := make([]*models.AggregationCode, 0, len(codes))

	for _, code := range codes {
		// Создаем код L00 со статусом "used" (так как он уже использован в агрегации)
		aggCode := models.NewAggregationCode(m.currentTaskID, code, models.CodeLevelL00)
		aggCode.Status = models.AggregationCodeStatusUsed
		aggCode.ParentCodeID = &l01ID // Привязываем к коду L01

		// Устанавливаем время использования
		now := time.Now()
		aggCode.UsedAt = &now

		aggregationCodes = append(aggregationCodes, aggCode)
	}

	// Сохраняем все коды одним запросом
	if err := m.db.SaveAggregationCodes(aggregationCodes); err != nil {
		return fmt.Errorf("ошибка сохранения кодов L00 в БД: %v", err)
	}

	m.logger.Infof("📝 Сохранено %d кодов L00 со статусом 'used', привязанных к L01 ID: %d",
		len(codes), l01ID)

	return nil
}

// updateTaskProgress обновляет прогресс задачи
func (m *AggregationManager) updateTaskProgress(processedCount int) error {
	if m.currentTask == nil {
		return fmt.Errorf("нет активной задачи для обновления прогресса")
	}

	m.currentTask.L00Processed += processedCount
	m.currentTask.L01Created += 1 // Увеличиваем счетчик созданных L01

	if err := m.db.UpdateAggregationTask(m.currentTask); err != nil {
		return fmt.Errorf("ошибка обновления прогресса задачи: %v", err)
	}

	m.logger.Infof("📊 Прогресс задачи обновлен: L00 обработано %d, L01 создано %d, L02 создано %d",
		m.currentTask.L00Processed, m.currentTask.L01Created, m.currentTask.L02Created)
	return nil
}

// reserveL02Code резервирует код L02 для текущей паллеты
func (m *AggregationManager) reserveL02Code() error {
	// Ищем коды L02 со статусом "pending"
	l02Codes, err := m.db.GetAggregationCodesByLevel(m.currentTaskID, "l_02", "pending")
	if err != nil {
		return fmt.Errorf("ошибка поиска в БД: %v", err)
	}

	if len(l02Codes) == 0 {
		return fmt.Errorf("нет доступных кодов L02 со статусом pending")
	}

	// Берем первый доступный код
	firstCode := l02Codes[0]
	m.logger.Infof("📦 Найдено кодов L02 со статусом pending: %d, выбираем: %s",
		len(l02Codes), firstCode.Code)

	m.reservedL02Code = firstCode
	return nil
}

// releaseReservedL02Code освобождает зарезервированный код L02
func (m *AggregationManager) releaseReservedL02Code() {
	m.reservedL02Code = nil
	m.l01CountInL02 = 0
}

// processL02Aggregation обрабатывает агрегацию L02
func (m *AggregationManager) processL02Aggregation(l01ID int) error {
	// Проверяем что у нас есть зарезервированный код L02
	if m.reservedL02Code == nil {
		m.logger.Warn("Нет зарезервированного кода L02, пропускаем агрегацию L02")
		return nil
	}

	// 1. Привязываем L01 к зарезервированному L02
	// Обновляем ParentCodeID для L01 кода
	if err := m.updateL01ParentCode(l01ID, m.reservedL02Code.ID); err != nil {
		m.logger.Errorf("❌ Ошибка привязки L01 к L02: %v", err)
		return err
	}

	// 2. Увеличиваем счетчик коробок в паллете
	m.l01CountInL02++
	m.logger.Infof("📦 Коробка L01 добавлена в паллету L02: %s (%d/%d)",
		m.reservedL02Code.Code, m.l01CountInL02, m.currentTask.L01Per02)

	// 3. Проверяем достижение лимита паллеты
	if m.l01CountInL02 >= m.currentTask.L01Per02 {
		m.logger.Infof("🎯 Паллета заполнена! Печатаем этикетку L02: %s", m.reservedL02Code.Code)

		// Печатаем этикетку L02
		if err := m.performL02LabelPrint(); err != nil {
			m.logger.Errorf("❌ Ошибка печати этикетки L02: %v", err)
			return err
		}

		// Освобождаем зарезервированный L02 (паллета завершена)
		m.releaseReservedL02Code()
	}

	return nil
}

// updateL01ParentCode обновляет ParentCodeID для кода L01
func (m *AggregationManager) updateL01ParentCode(l01ID, l02ID int) error {
	if m.currentTask == nil {
		return fmt.Errorf("нет активной задачи для обновления ParentCodeID")
	}

	if err := m.db.UpdateAggregationCodeParent(l01ID, l02ID); err != nil {
		return fmt.Errorf("ошибка обновления ParentCodeID для кода L01: %v", err)
	}

	m.logger.Infof("✅ ParentCodeID для кода L01 обновлен: L01 ID: %d, L02 ID: %d", l01ID, l02ID)
	return nil
}

// performL02LabelPrint печатает этикетку L02
func (m *AggregationManager) performL02LabelPrint() error {
	// Создаем данные для этикетки
	now := time.Now()
	productionDate := now.Format("02.01.2006")
	labelData := models.NewAggregationBoxLabelData(m.reservedL02Code.Code, m.getProductName(), productionDate)

	m.logger.Infof("Подготовка к печати этикетки L02: %s", m.reservedL02Code.Code)
	m.logger.Infof("Продукт: %s", m.getProductName())
	m.logger.Infof("Дата производства: %s", productionDate)

	// Проверяем подключение к принтеру
	if m.printer == nil {
		m.logger.Error("Принтер не инициализирован")
		return nil
	}

	// Читаем шаблон этикетки
	templateData, err := os.ReadFile("templates/aggregation_box_label.tspl")
	if err != nil {
		m.logger.Errorf("Ошибка чтения шаблона этикетки: %v", err)
		return nil
	}

	template := string(templateData)
	m.logger.Infof("Шаблон этикетки загружен, размер: %d байт", len(template))

	// Заполняем шаблон данными
	filledTemplate := labelData.FillTemplate(template)
	m.logger.Infof("Шаблон заполнен данными, размер: %d байт", len(filledTemplate))

	// Задержка 2 секунды перед печатью этикетки L02
	m.logger.Infof("⏳ Ожидание 2 секунды перед печатью этикетки L02...")
	time.Sleep(2 * time.Second)

	// Отправляем на печать
	if err := m.printer.Print(filledTemplate); err != nil {
		m.logger.Errorf("Ошибка печати этикетки L02: %v", err)
		return nil
	}

	// Сохраняем последнюю напечатанную этикетку для повторной печати
	m.lastPrintedLabel = filledTemplate
	m.lastPrintedLabelType = "L02"
	m.lastPrintedCode = m.reservedL02Code.Code
	m.logger.Infof("💾 Сохранена последняя этикетка L02 для повторной печати: %s", m.reservedL02Code.Code)

	// Обновляем статус кода L02 на "used"
	if err := m.db.UpdateAggregationCodeStatus(m.reservedL02Code.ID, models.AggregationCodeStatusUsed); err != nil {
		m.logger.Errorf("❌ Ошибка обновления статуса кода L02: %v", err)
		// Продолжаем работу, так как этикетка уже напечатана
	} else {
		m.logger.Infof("✅ Статус кода L02 обновлен на 'used': %s", m.reservedL02Code.Code)
	}

	// Обновляем прогресс задачи - увеличиваем счетчик L02
	if m.currentTask != nil {
		m.currentTask.L02Created += 1
		if err := m.db.UpdateAggregationTask(m.currentTask); err != nil {
			m.logger.Errorf("❌ Ошибка обновления прогресса L02: %v", err)
		} else {
			m.logger.Infof("📊 Счетчик L02 обновлен: %d", m.currentTask.L02Created)
		}
	}

	m.logger.Infof("✅ Этикетка L02 успешно отправлена на печать: %s", m.reservedL02Code.Code)
	return nil
}

// ReprintLastLabel повторно печатает последнюю этикетку
func (m *AggregationManager) ReprintLastLabel() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Проверяем что есть сохраненная этикетка
	if m.lastPrintedLabel == "" {
		return fmt.Errorf("нет сохраненной этикетки для повторной печати")
	}

	// Проверяем подключение к принтеру
	if m.printer == nil {
		return fmt.Errorf("принтер не инициализирован")
	}

	m.logger.Infof("🔄 Повторная печать последней этикетки %s: %s", m.lastPrintedLabelType, m.lastPrintedCode)

	// Отправляем на печать
	if err := m.printer.Print(m.lastPrintedLabel); err != nil {
		m.logger.Errorf("❌ Ошибка повторной печати этикетки %s: %v", m.lastPrintedLabelType, err)
		return fmt.Errorf("ошибка печати: %v", err)
	}

	m.logger.Infof("✅ Последняя этикетка %s успешно переиздана: %s", m.lastPrintedLabelType, m.lastPrintedCode)
	return nil
}

// GetLastPrintedLabelInfo возвращает информацию о последней напечатанной этикетке
func (m *AggregationManager) GetLastPrintedLabelInfo() (labelType, code string, hasLabel bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.lastPrintedLabel == "" {
		return "", "", false
	}

	return m.lastPrintedLabelType, m.lastPrintedCode, true
}
