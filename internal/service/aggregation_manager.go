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
	codeLength  int // Ожидаемая длина кода для валидации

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

	// Настройки поведения
	allowPartialBoxes bool // Разрешить агрегацию неполных коробов
}

// NewAggregationManager создает новый менеджер агрегации
func NewAggregationManager(
	database *db.Database,
	cameraAddress string,
	cameraScanCommand string,
	cameraAnswerNoRead string,
	printerAddress string,
	codeLength int,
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
		codeLength:     codeLength,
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

// SetAllowPartialBoxes включает/выключает режим агрегации неполных коробов
func (m *AggregationManager) SetAllowPartialBoxes(allow bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.allowPartialBoxes = allow
	m.logger.Infof("Режим агрегации неполных коробов: %v", allow)
}

// GetAllowPartialBoxes возвращает текущее состояние режима неполных коробов
func (m *AggregationManager) GetAllowPartialBoxes() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.allowPartialBoxes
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
		m.logger.Debug("Агрегация уже остановлена")
		return nil // Уже остановлен
	}

	m.logger.Info("Начинаем остановку агрегации...")

	// Отменяем контекст (это остановит scanLoop)
	if m.cancelFunc != nil {
		m.logger.Debug("Отменяем контекст для остановки цикла сканирования")
		m.cancelFunc()
		m.cancelFunc = nil
	}

	// Останавливаем тикер
	if m.ticker != nil {
		m.logger.Debug("Останавливаем тикер")
		m.ticker.Stop()
		m.ticker = nil
	}

	// Отключаемся от камеры
	if m.camera != nil {
		m.logger.Debug("Отключаем камеру")
		m.camera.Disconnect()
	}

	// Отключаемся от принтера
	if m.printer != nil {
		m.logger.Debug("Отключаем принтер")
		m.printer.Close()
	}

	// Освобождаем зарезервированный код при остановке
	m.releaseReservedL01Code()
	m.releaseReservedL02Code()

	m.running = false
	m.logger.Info("✅ Агрегация полностью остановлена")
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
			m.logger.Info("Цикл агрегации остановлен по контексту")
			return
		case <-m.ticker.C:
			m.performAggregationCycle(ctx)
		}
	}
}

// performAggregationCycle выполняет один цикл агрегации
func (m *AggregationManager) performAggregationCycle(ctx context.Context) {
	// Проверяем контекст - если агрегация была остановлена, выходим
	select {
	case <-ctx.Done():
		m.logger.Debug("Цикл агрегации прерван по контексту")
		return
	default:
		// Продолжаем выполнение
	}

	// Проверяем статус выполнения с блокировкой
	m.mu.Lock()
	running := m.running
	m.mu.Unlock()

	if !running {
		m.logger.Debug("Цикл агрегации прерван - сервис остановлен")
		return
	}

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
	// Дополнительная проверка перед обращением к камере (критическое место для race condition)
	select {
	case <-ctx.Done():
		m.logger.Debug("Прерываем сканирование - контекст отменен")
		return
	default:
		// Продолжаем
	}

	// Проверяем что камера не была отключена
	m.mu.Lock()
	cameraAvailable := m.running && m.camera != nil
	m.mu.Unlock()

	if !cameraAvailable {
		m.logger.Debug("Пропускаем сканирование - камера недоступна или сервис остановлен")
		return
	}

	result, err := m.camera.Scan()
	if err != nil {
		m.logger.Errorf("Ошибка при сканировании: %v", err)
		return
	}

	// 2. Проверяем результат
	if result == "" || result == m.noReadValue {
		return // Нет кодов для обработки
	}

	m.logger.Debugf("Результат сканирования: %s", result)

	// 3. Обрабатываем результат агрегации
	codes := m.processScannedResult(result)
	if len(codes) == 0 {
		return // Нет валидных кодов
	}

	m.logger.Debugf("Обработано кодов: %d -> %v", len(codes), codes)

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

	m.logger.Debugf("Получено кодов от сканера: %d", len(rawCodes))

	// 2. Очищаем коды от GS символов (как в ScannerManager)
	cleanCodes := make([]string, 0, len(rawCodes))
	for i, code := range rawCodes {
		// Удаляем символ GS (ASCII 29)
		cleanCode := strings.ReplaceAll(code, "\x1d", "")

		m.logger.Debugf("Код %d: '%s' (длина: %d) -> '%s' (длина: %d)",
			i+1, code, len(code), cleanCode, len(cleanCode))

		// 3. Проверяем длину кода (должна соответствовать настройке в конфигурации)
		if len(cleanCode) != m.codeLength {
			m.logger.Warnf("Пропускаем код с некорректной длиной: '%s' (длина: %d, ожидается: %d)",
				cleanCode, len(cleanCode), m.codeLength)
			continue
		}

		// 4. Проверяем что код не пустой
		if cleanCode == "" {
			m.logger.Warnf("Пропускаем пустой код")
			continue
		}

		cleanCodes = append(cleanCodes, cleanCode)
	}

	m.logger.Debugf("Валидных кодов после обработки: %d", len(cleanCodes))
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

	m.logger.Debugf("Проверка количества кодов: получено %d, ожидается %d", actualCount, expectedCount)

	// Проверяем количество кодов
	if actualCount < expectedCount {
		if m.allowPartialBoxes {
			m.logger.Infof("⚠️ Недостаточно кодов: %d < %d, но разрешены неполные коробы - продолжаем агрегацию", actualCount, expectedCount)
		} else {
			m.logger.Infof("❌ Недостаточно кодов: %d < %d, этикетка НЕ печатается", actualCount, expectedCount)
			return nil
		}
	}

	if actualCount > expectedCount {
		m.logger.Infof("❌ Слишком много кодов: %d > %d, этикетка НЕ печатается", actualCount, expectedCount)
		return nil
	}

	// Выполняем агрегацию L01
	if actualCount == expectedCount {
		m.logger.Infof("✅ Правильное количество кодов (%d), проверяем агрегацию L01", actualCount)
	} else {
		m.logger.Infof("🔧 Неполный короб (%d из %d), выполняем агрегацию L01", actualCount, expectedCount)
	}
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

	// 3. СНАЧАЛА проверяем коды L00 в БД - если не найдены, игнорируем
	if err := m.validateL00CodesInDatabase(codes); err != nil {
		m.logger.Warnf("⚠️ Коды L00 не прошли проверку БД, игнорируем агрегацию: %v", err)
		// НЕ освобождаем зарезервированный код - продолжаем ждать правильные L00 для этого же L01
		return nil // Игнорируем, не печатаем этикетку
	}

	// 4. Печатаем этикетку L01 (только если коды прошли проверку!)
	m.printL01Label(l01Code.Code, m.getProductName(), len(codes))

	// 5. Обновляем статус кода L01 на "used"
	if err := m.db.UpdateAggregationCodeStatus(l01Code.ID, models.AggregationCodeStatusUsed); err != nil {
		m.logger.Errorf("❌ Ошибка обновления статуса кода L01: %v", err)
		// Продолжаем работу, так как этикетка уже напечатана
	} else {
		m.logger.Infof("✅ Статус кода L01 обновлен на 'used': %s", l01Code.Code)
	}

	// 6. Сохраняем/обновляем коды L00 в базу данных
	if err := m.saveL00Codes(codes, l01Code.ID); err != nil {
		m.logger.Errorf("❌ Ошибка сохранения кодов L00: %v", err)
		// Продолжаем работу, так как этикетка уже напечатана
	} else {
		m.logger.Infof("✅ Коды L00 сохранены в базу данных (%d кодов)", len(codes))
	}

	// 7. Сохраняем коды как обработанные (защита от повторной печати)
	m.markCodesAsProcessed(codes)

	// 8. Привязываем L01 к L02 и проверяем лимит паллеты (ПЕРЕД освобождением L01!)
	if err := m.processL02Aggregation(l01Code.ID); err != nil {
		m.logger.Errorf("❌ Ошибка обработки агрегации L02: %v", err)
		// Не критично, продолжаем работу
	}

	// 9. Освобождаем зарезервированный код (он уже использован) - ПОСЛЕ обработки L02!
	m.releaseReservedL01Code()

	// 10. Обновляем прогресс задачи
	if err := m.updateTaskProgress(len(codes)); err != nil {
		m.logger.Errorf("❌ Ошибка обновления прогресса задачи: %v", err)
		// Не критично, продолжаем работу
	}

	m.logger.Infof("✅ Этикетка L01 агрегации напечатана для кода: %s", l01Code.Code)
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

// printL01Label печатает этикетка L01 с данными
func (m *AggregationManager) printL01Label(l01Code, productName string, l00Count int) error {
	// Создаем данные для этикетки
	productionDate := m.getProductionDate()
	labelData := models.NewAggregationBoxLabelData(l01Code, productName, productionDate, l00Count)

	m.logger.Infof("Подготовка к печати этикетки L01: %s", l01Code)
	m.logger.Infof("Продукт: %s", productName)
	m.logger.Infof("Дата производства: %s", productionDate)

	// Проверяем подключение к принтеру
	if m.printer == nil {
		m.logger.Error("Принтер не инициализирован")
		return nil
	}

	// Выбираем шаблон в зависимости от L01Template
	templatePath := m.getL01TemplatePath()

	// Читаем шаблон этикетки
	templateData, err := os.ReadFile(templatePath)
	if err != nil {
		m.logger.Errorf("Ошибка чтения шаблона этикетки %s: %v", templatePath, err)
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

// getL01TemplatePath возвращает путь к шаблону в зависимости от L01Template
func (m *AggregationManager) getL01TemplatePath() string {
	if m.currentTask != nil && m.currentTask.L01Template == "group" {
		m.logger.Infof("🏷️ Используем шаблон для групповых упаковок: l01_template.tspl")
		return "templates/l01_template.tspl"
	}

	m.logger.Infof("🏷️ Используем стандартный шаблон: aggregation_box_label.tspl")
	return "templates/aggregation_box_label.tspl"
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
	if m.currentTask == nil {
		return fmt.Errorf("нет активной задачи для сохранения кодов")
	}

	m.logger.Infof("🔍 saveL00Codes вызван для %d кодов, режим задачи: %s", len(codes), m.currentTask.Mode)
	m.logger.Infof("🔍 Коды для сохранения: %v", codes)
	m.logger.Infof("🔍 L01 ID: %d", l01ID)

	// Проверяем режим агрегации
	if m.currentTask.Mode == models.AggregationModePredefined {
		m.logger.Infof("✅ Режим predefined - обновляем статус существующих кодов")
		// Режим predefined: коды уже в БД, нужно обновить статус
		return m.updateL00CodesStatus(codes, l01ID)
	} else {
		m.logger.Infof("✅ Режим scan_on_fly - создаем новые записи")
		// Режим scan_on_fly: создаем новые записи в БД
		return m.createL00Codes(codes, l01ID)
	}
}

// updateL00CodesStatus обновляет статус существующих кодов L00 в режиме predefined
func (m *AggregationManager) updateL00CodesStatus(codes []string, l01ID int) error {
	m.logger.Infof("🔍 updateL00CodesStatus: поиск кодов в БД для задачи %s", m.currentTaskID)

	// 1. Ищем коды в БД
	existingCodes, err := m.db.GetAggregationCodesByValue(m.currentTaskID, codes)
	if err != nil {
		m.logger.Errorf("❌ Ошибка поиска кодов L00 в БД: %v", err)
		return fmt.Errorf("ошибка поиска кодов L00 в БД: %v", err)
	}

	m.logger.Infof("🔍 Найдено кодов L00 в БД: %d из %d", len(existingCodes), len(codes))

	// Логируем найденные коды
	for i, code := range existingCodes {
		m.logger.Infof("🔍 Найденный код %d: '%s', статус: '%s', ID: %d", i+1, code.Code, code.Status, code.ID)
	}

	// 2. Проверяем, что все коды найдены
	if len(existingCodes) != len(codes) {
		// Создаем карту найденных кодов для детального анализа
		foundCodes := make(map[string]bool)
		for _, code := range existingCodes {
			foundCodes[code.Code] = true
		}

		// Ищем отсутствующие коды
		missingCodes := make([]string, 0)
		for _, code := range codes {
			if !foundCodes[code] {
				missingCodes = append(missingCodes, code)
			}
		}

		m.logger.Errorf("❌ Не найдены коды L00 в БД: %v", missingCodes)
		return fmt.Errorf("не найдены коды L00 в БД: %v", missingCodes)
	}

	// 3. Обновляем статус каждого кода
	updatedCount := 0

	for _, existingCode := range existingCodes {
		m.logger.Infof("🔍 Обрабатываем код '%s' со статусом '%s'", existingCode.Code, existingCode.Status)

		// Проверяем текущий статус
		if existingCode.Status != models.AggregationCodeStatusPending {
			m.logger.Warnf("⚠️ Код L00 '%s' уже имеет статус '%s', пропускаем", existingCode.Code, existingCode.Status)
			continue
		}

		// Обновляем статус на "used"
		m.logger.Infof("🔍 Обновляем статус кода '%s' на 'used'", existingCode.Code)
		if err := m.db.UpdateAggregationCodeStatus(existingCode.ID, models.AggregationCodeStatusUsed); err != nil {
			m.logger.Errorf("❌ Ошибка обновления статуса кода L00 '%s': %v", existingCode.Code, err)
			continue
		}

		// Привязываем к L01
		m.logger.Infof("🔍 Привязываем код '%s' к L01 ID: %d", existingCode.Code, l01ID)
		if err := m.db.UpdateAggregationCodeParent(existingCode.ID, l01ID); err != nil {
			m.logger.Errorf("❌ Ошибка привязки кода L00 '%s' к L01: %v", existingCode.Code, err)
			continue
		}

		updatedCount++
		m.logger.Infof("✅ Статус кода L00 '%s' обновлен на 'used', привязан к L01 ID: %d", existingCode.Code, l01ID)
	}

	m.logger.Infof("📝 Обновлено статусов кодов L00: %d из %d (режим: predefined)", updatedCount, len(codes))
	return nil
}

// createL00Codes создает новые записи кодов L00 в режиме scan_on_fly
func (m *AggregationManager) createL00Codes(codes []string, l01ID int) error {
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

	m.logger.Infof("📝 Создано %d новых кодов L00 со статусом 'used', привязанных к L01 ID: %d (режим: scan_on_fly)",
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

	// Восстанавливаем счетчик L01 кодов, уже привязанных к этому L02
	l01Count, err := m.db.CountL01CodesByL02Parent(m.currentTaskID, firstCode.ID)
	if err != nil {
		m.logger.Errorf("❌ Ошибка подсчета L01 кодов для L02 %s: %v", firstCode.Code, err)
		// Продолжаем с нулевым счетчиком
		l01Count = 0
	}

	m.reservedL02Code = firstCode
	m.l01CountInL02 = l01Count

	m.logger.Infof("✅ Зарезервирован код L02: %s, уже содержит коробок L01: %d/%d",
		firstCode.Code, m.l01CountInL02, m.currentTask.L01Per02)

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
		m.logger.Infof("🎯 Паллета заполнена! Печатаем этикетка L02: %s", m.reservedL02Code.Code)

		// Печатаем этикетка L02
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

// performL02LabelPrint печатает этикетка L02
func (m *AggregationManager) performL02LabelPrint() error {
	// Создаем данные для этикетки паллеты (L02)
	productionDate := m.getProductionDate()
	labelData := models.NewAggregationPalletLabelData(
		m.reservedL02Code.Code,
		m.getProductName(),
		productionDate,
		m.currentTask.L01Per02, // количество коробок в паллете
	)

	m.logger.Infof("Подготовка к печати этикетки L02: %s", m.reservedL02Code.Code)
	m.logger.Infof("Продукт: %s", m.getProductName())
	m.logger.Infof("Дата производства: %s", productionDate)
	m.logger.Infof("Коробок в паллете: %d", m.currentTask.L01Per02)

	// Проверяем подключение к принтеру
	if m.printer == nil {
		m.logger.Error("Принтер не инициализирован")
		return nil
	}

	// Читаем шаблон этикетки паллеты (L02)
	templateData, err := os.ReadFile("templates/aggregation_pallet_label.tspl")
	if err != nil {
		m.logger.Errorf("Ошибка чтения шаблона этикетки L02: %v", err)
		return nil
	}

	template := string(templateData)
	m.logger.Infof("Шаблон этикетки L02 загружен, размер: %d байт", len(template))

	// Заполняем шаблон данными
	filledTemplate := labelData.FillTemplate(template)
	m.logger.Infof("Шаблон L02 заполнен данными, размер: %d байт", len(filledTemplate))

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

// ReprintLastLabel повторно печатает последнюю этикетка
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

// validateL00CodesInDatabase проверяет коды L00 в базе данных
func (m *AggregationManager) validateL00CodesInDatabase(codes []string) error {
	if m.currentTask == nil {
		return fmt.Errorf("нет активной задачи для проверки кодов L00")
	}

	m.logger.Infof("🔍 Проверка кодов L00 в базе данных для задачи %s", m.currentTaskID)

	// Режим scan_on_fly - коды создаются на лету, проверка не нужна
	if m.currentTask.Mode == models.AggregationModeScanOnFly {
		m.logger.Infof("✅ Режим scan_on_fly - пропускаем проверку кодов в БД")
		return nil
	}

	// Режим predefined - проверяем что коды есть в БД
	existingCodes, err := m.db.GetAggregationCodesByValue(m.currentTaskID, codes)
	if err != nil {
		return fmt.Errorf("ошибка поиска кодов L00 в БД: %v", err)
	}

	if len(existingCodes) == 0 {
		return fmt.Errorf("ни один код L00 не найден в БД")
	}

	if len(existingCodes) != len(codes) {
		return fmt.Errorf("найдено только %d из %d кодов L00 в БД", len(existingCodes), len(codes))
	}

	m.logger.Infof("✅ Все коды L00 найдены в базе данных (%d кодов)", len(codes))
	return nil
}

// getProductionDate получает дату производства из текущей задачи
func (m *AggregationManager) getProductionDate() string {
	if m.currentTask != nil && m.currentTask.Data != "" {
		// Пытаемся распарсить дату из поля Data (формат DD.MM.YYYY)
		if parsedDate, err := time.Parse("02.01.2006", m.currentTask.Data); err == nil {
			return parsedDate.Format("02.01.2006")
		}

		// Если не удалось распарсить, возвращаем как есть
		m.logger.Warnf("Не удалось распарсить дату '%s', используем как есть", m.currentTask.Data)
		return m.currentTask.Data
	}

	// Если нет данных в задаче, используем текущую дату
	return time.Now().Format("02.01.2006")
}

// ensurePrinterConnection проверяет и восстанавливает подключение к принтеру
func (m *AggregationManager) ensurePrinterConnection() error {
	if m.printer == nil {
		return fmt.Errorf("принтер не инициализирован")
	}

	// Пытаемся переподключиться к принтеру
	if err := m.printer.Connect(); err != nil {
		m.logger.Errorf("❌ Не удалось переподключиться к принтеру: %v", err)
		return fmt.Errorf("не удалось переподключиться к принтеру: %v", err)
	}

	m.logger.Info("✅ Принтер успешно переподключен")
	return nil
}

// printWithRetry печатает с автоматическим переподключением при ошибке
func (m *AggregationManager) printWithRetry(data string, labelType string) error {
	// Первая попытка печати
	if err := m.printer.Print(data); err != nil {
		m.logger.Warnf("⚠️ Ошибка печати %s, пытаемся переподключиться: %v", labelType, err)

		// Пытаемся переподключиться
		if reconnectErr := m.ensurePrinterConnection(); reconnectErr != nil {
			return fmt.Errorf("ошибка печати %s и переподключения: %v", labelType, reconnectErr)
		}

		// Вторая попытка печати после переподключения
		if err := m.printer.Print(data); err != nil {
			return fmt.Errorf("ошибка печати %s после переподключения: %v", labelType, err)
		}

		m.logger.Infof("✅ Печать %s успешна после переподключения", labelType)
	}

	return nil
}

// ReprintByL00Code печатает этикетка L01 по L00 коду
func (m *AggregationManager) ReprintByL00Code(l00Code string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.logger.Infof("🔍 Поиск этикетки L01 для L00 кода: %s", l00Code)

	// Находим L01 код по L00 коду во всех задачах
	l01Code, task, err := m.db.GetL01CodeByL00Code(l00Code)
	if err != nil {
		m.logger.Errorf("❌ Ошибка поиска L01 для L00 '%s': %v", l00Code, err)
		return fmt.Errorf("ошибка поиска L01 для L00 '%s': %v", l00Code, err)
	}

	m.logger.Infof("✅ Найден L01 код: %s для L00: %s (задача: %s)", l01Code.Code, l00Code, task.ID)

	// Проверяем подключение к принтеру
	if m.printer == nil {
		return fmt.Errorf("принтер не инициализирован")
	}

	// Генерируем этикетку заново используя данные из найденной задачи
	productionDate := m.getProductionDateFromTask(task)
	productName := task.GTINName

	// Получаем количество L00 кодов для этого L01 из БД
	l00Count, err := m.db.CountL00CodesByL01Parent(l01Code.ID)
	if err != nil {
		m.logger.Errorf("❌ Ошибка подсчета L00 кодов для L01 %s: %v", l01Code.Code, err)
		l00Count = 0 // Используем 0 если не удалось получить
	}

	labelData := models.NewAggregationBoxLabelData(l01Code.Code, productName, productionDate, l00Count)

	m.logger.Infof("📄 Генерация этикетки L01: %s", l01Code.Code)
	m.logger.Infof("Продукт: %s", productName)
	m.logger.Infof("Дата производства: %s", productionDate)

	// Определяем шаблон для данной задачи
	var templatePath string
	if task.L01Template == "group" {
		templatePath = "templates/l01_template.tspl"
		m.logger.Infof("🏷️ Используем шаблон для групповых упаковок: l01_template.tspl")
	} else {
		templatePath = "templates/aggregation_box_label.tspl"
		m.logger.Infof("🏷️ Используем стандартный шаблон: aggregation_box_label.tspl")
	}

	// Читаем шаблон этикетки
	templateData, err := os.ReadFile(templatePath)
	if err != nil {
		m.logger.Errorf("❌ Ошибка чтения шаблона этикетки %s: %v", templatePath, err)
		return fmt.Errorf("ошибка чтения шаблона: %v", err)
	}

	template := string(templateData)
	filledTemplate := labelData.FillTemplate(template)

	m.logger.Infof("🖨️ Печать этикетки L01: %s (по L00: %s)", l01Code.Code, l00Code)

	// Печатаем с переподключением
	if err := m.printWithRetry(filledTemplate, "L01"); err != nil {
		m.logger.Errorf("❌ Ошибка печати этикетки L01: %v", err)
		return fmt.Errorf("ошибка печати: %v", err)
	}

	// Обновляем информацию о последней этикетке
	m.lastPrintedLabel = filledTemplate
	m.lastPrintedLabelType = "L01"
	m.lastPrintedCode = l01Code.Code

	m.logger.Infof("✅ Этикетка L01 успешно перепечатана: %s (по L00: %s)", l01Code.Code, l00Code)
	return nil
}

// getProductionDateFromTask получает дату производства из указанной задачи
func (m *AggregationManager) getProductionDateFromTask(task *models.AggregationTask) string {
	if task != nil && task.Data != "" {
		// Пытаемся распарсить дату из поля Data (формат DD.MM.YYYY)
		if parsedDate, err := time.Parse("02.01.2006", task.Data); err == nil {
			return parsedDate.Format("02.01.2006")
		}

		// Если не удалось распарсить, возвращаем как есть
		m.logger.Warnf("Не удалось распарсить дату '%s', используем как есть", task.Data)
		return task.Data
	}

	// Если нет данных в задаче, используем текущую дату
	return time.Now().Format("02.01.2006")
}

// ForceAggregationResult содержит результат принудительной агрегации
type ForceAggregationResult struct {
	CodesFound    []string // Найденные коды
	CodesCount    int      // Количество найденных кодов
	ExpectedCount int      // Ожидаемое количество кодов
	CanAggregate  bool     // Можно ли выполнить агрегацию
	Error         string   // Ошибка если есть
}

// ForceAggregationScan выполняет одиночное сканирование для принудительной агрегации
func (m *AggregationManager) ForceAggregationScan() (*ForceAggregationResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Проверяем что агрегация остановлена
	if m.running {
		return nil, fmt.Errorf("агрегация должна быть остановлена для принудительной агрегации")
	}

	// Проверяем наличие активной задачи
	if m.currentTask == nil {
		if err := m.loadCurrentTask(); err != nil {
			return nil, fmt.Errorf("ошибка загрузки задачи: %v", err)
		}
	}

	if m.currentTask == nil {
		return nil, fmt.Errorf("нет активной задачи агрегации")
	}

	// Проверяем подключение к камере
	if m.camera == nil {
		return nil, fmt.Errorf("камера не инициализирована")
	}

	// Переподключаемся к камере (так как при остановке агрегации камера отключается)
	if err := m.camera.Connect(); err != nil {
		return nil, fmt.Errorf("ошибка подключения к камере: %v", err)
	}

	m.logger.Info("🔍 Принудительное сканирование для неполного короба")

	// Выполняем одиночное сканирование
	result, err := m.camera.Scan()
	if err != nil {
		return &ForceAggregationResult{
			Error: fmt.Sprintf("ошибка сканирования: %v", err),
		}, nil
	}

	// Обрабатываем результат сканирования
	if result == "" || result == m.noReadValue {
		return &ForceAggregationResult{
			CodesFound:    []string{},
			CodesCount:    0,
			ExpectedCount: m.currentTask.L00Per01,
			CanAggregate:  false,
			Error:         "коды не найдены",
		}, nil
	}

	// Обрабатываем найденные коды
	codes := m.processScannedResult(result)

	m.logger.Infof("🔍 Принудительное сканирование: найдено %d кодов из %d ожидаемых",
		len(codes), m.currentTask.L00Per01)

	// Определяем можно ли выполнить агрегацию
	canAggregate := len(codes) > 0 && len(codes) < m.currentTask.L00Per01

	result_obj := &ForceAggregationResult{
		CodesFound:    codes,
		CodesCount:    len(codes),
		ExpectedCount: m.currentTask.L00Per01,
		CanAggregate:  canAggregate,
	}

	if !canAggregate {
		if len(codes) == 0 {
			result_obj.Error = "не найдено ни одного кода"
		} else if len(codes) >= m.currentTask.L00Per01 {
			result_obj.Error = fmt.Sprintf("найдено полное количество кодов (%d), используйте обычную агрегацию", len(codes))
		}
	}

	return result_obj, nil
}

// ForceAggregationConfirm выполняет подтвержденную принудительную агрегацию
func (m *AggregationManager) ForceAggregationConfirm(codes []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Проверяем что агрегация остановлена
	if m.running {
		return fmt.Errorf("агрегация должна быть остановлена для принудительной агрегации")
	}

	// Проверяем наличие активной задачи
	if m.currentTask == nil {
		return fmt.Errorf("нет активной задачи агрегации")
	}

	// Проверяем что есть коды для агрегации
	if len(codes) == 0 {
		return fmt.Errorf("нет кодов для агрегации")
	}

	// Проверяем что количество кодов меньше ожидаемого (неполный короб)
	if len(codes) >= m.currentTask.L00Per01 {
		return fmt.Errorf("количество кодов (%d) не меньше ожидаемого (%d), используйте обычную агрегацию",
			len(codes), m.currentTask.L00Per01)
	}

	m.logger.Infof("🔧 Принудительная агрегация неполного короба: %d кодов из %d",
		len(codes), m.currentTask.L00Per01)

	// Резервируем код L01 если еще не зарезервирован
	if m.reservedL01Code == nil {
		if err := m.reserveL01Code(); err != nil {
			return fmt.Errorf("не удалось зарезервировать код L01: %v", err)
		}
	}

	// Резервируем код L02 если еще не зарезервирован
	if m.reservedL02Code == nil {
		if err := m.reserveL02Code(); err != nil {
			m.logger.Errorf("❌ Не удалось зарезервировать код L02: %v", err)
			// Продолжаем работу - L02 не критичен для L01 агрегации
		}
	}

	// Выполняем принудительную агрегацию (аналогично performL01Aggregation, но без проверки количества)
	if err := m.performForceL01Aggregation(codes); err != nil {
		return fmt.Errorf("ошибка принудительной агрегации: %v", err)
	}

	m.logger.Infof("✅ Принудительная агрегация неполного короба выполнена успешно")
	return nil
}

// performForceL01Aggregation выполняет принудительную агрегацию L01 для неполного короба
func (m *AggregationManager) performForceL01Aggregation(codes []string) error {
	m.logger.Infof("🔗 Принудительная агрегация L01 для неполного короба: %v", codes)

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

	// 3. Проверяем коды L00 в БД (если нужно)
	if err := m.validateL00CodesInDatabase(codes); err != nil {
		m.logger.Warnf("⚠️ Коды L00 не прошли проверку БД, принудительно продолжаем: %v", err)
		// В принудительном режиме игнорируем ошибки проверки БД
	}

	// 4. Печатаем этикетку L01 с отметкой о неполном коробе
	if err := m.printForceL01Label(l01Code.Code, m.getProductName(), len(codes), m.currentTask.L00Per01); err != nil {
		m.logger.Errorf("❌ Ошибка печати этикетки L01: %v", err)
		return fmt.Errorf("ошибка печати этикетки: %v", err)
	}

	// 5. Обновляем статус кода L01 на "used"
	if err := m.db.UpdateAggregationCodeStatus(l01Code.ID, models.AggregationCodeStatusUsed); err != nil {
		m.logger.Errorf("❌ Ошибка обновления статуса кода L01: %v", err)
		// Продолжаем работу, так как этикетка уже напечатана
	} else {
		m.logger.Infof("✅ Статус кода L01 обновлен на 'used': %s", l01Code.Code)
	}

	// 6. Сохраняем/обновляем коды L00 в базу данных
	if err := m.saveL00Codes(codes, l01Code.ID); err != nil {
		m.logger.Errorf("❌ Ошибка сохранения кодов L00: %v", err)
		// Продолжаем работу, так как этикетка уже напечатана
	} else {
		m.logger.Infof("✅ Коды L00 сохранены в базу данных (%d кодов)", len(codes))
	}

	// 7. Привязываем L01 к L02 и проверяем лимит паллеты
	if err := m.processL02Aggregation(l01Code.ID); err != nil {
		m.logger.Errorf("❌ Ошибка обработки агрегации L02: %v", err)
		// Не критично, продолжаем работу
	}

	// 8. Освобождаем зарезервированный код
	m.releaseReservedL01Code()

	// 9. Обновляем прогресс задачи
	if err := m.updateTaskProgress(len(codes)); err != nil {
		m.logger.Errorf("❌ Ошибка обновления прогресса задачи: %v", err)
		// Не критично, продолжаем работу
	}

	m.logger.Infof("✅ Принудительная агрегация L01 выполнена: %s ← %v (неполный короб: %d/%d)",
		l01Code.Code, codes, len(codes), m.currentTask.L00Per01)
	return nil
}

// printForceL01Label печатает этикетку L01 с отметкой о неполном коробе
func (m *AggregationManager) printForceL01Label(l01Code, productName string, actualCount, expectedCount int) error {
	// Создаем данные для этикетки
	productionDate := m.getProductionDate()
	labelData := models.NewAggregationBoxLabelData(l01Code, productName, productionDate, actualCount)

	m.logger.Infof("Подготовка к печати этикетки L01 (неполный короб): %s", l01Code)
	m.logger.Infof("Продукт: %s", productName)
	m.logger.Infof("Дата производства: %s", productionDate)
	m.logger.Infof("Количество: %d/%d (неполный короб)", actualCount, expectedCount)

	// Проверяем подключение к принтеру
	if m.printer == nil {
		m.logger.Error("Принтер не инициализирован")
		return fmt.Errorf("принтер не инициализирован")
	}

	// Переподключаемся к принтеру (так как при остановке агрегации принтер отключается)
	if err := m.ensurePrinterConnection(); err != nil {
		m.logger.Errorf("Ошибка переподключения к принтеру: %v", err)
		return fmt.Errorf("ошибка подключения к принтеру: %v", err)
	}

	// Выбираем шаблон в зависимости от L01Template
	templatePath := m.getL01TemplatePath()

	// Читаем шаблон этикетки
	templateData, err := os.ReadFile(templatePath)
	if err != nil {
		m.logger.Errorf("Ошибка чтения шаблона этикетки %s: %v", templatePath, err)
		return fmt.Errorf("ошибка чтения шаблона: %v", err)
	}

	template := string(templateData)
	m.logger.Infof("Шаблон этикетки загружен, размер: %d байт", len(template))

	// Заполняем шаблон данными
	filledTemplate := labelData.FillTemplate(template)

	// TODO: Добавить информацию о неполном коробе в шаблон
	// Можно добавить текст "НЕПОЛНЫЙ КОРОБ: X/Y шт" в шаблон

	m.logger.Infof("Шаблон заполнен данными, размер: %d байт", len(filledTemplate))

	// Печатаем с переподключением
	if err := m.printWithRetry(filledTemplate, "L01 (неполный короб)"); err != nil {
		m.logger.Errorf("Ошибка печати этикетки L01: %v", err)
		return fmt.Errorf("ошибка печати: %v", err)
	}

	// Сохраняем последнюю напечатанную этикетку для повторной печати
	m.lastPrintedLabel = filledTemplate
	m.lastPrintedLabelType = "L01"
	m.lastPrintedCode = l01Code
	m.logger.Infof("💾 Сохранена последняя этикетка L01 (неполный короб) для повторной печати: %s", l01Code)

	m.logger.Infof("✅ Этикетка L01 (неполный короб) успешно отправлена на печать: %s (%d/%d)",
		l01Code, actualCount, expectedCount)
	return nil
}
