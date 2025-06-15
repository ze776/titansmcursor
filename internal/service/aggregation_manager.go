package service

import (
	"context"
	"ezline/internal/db"
	"ezline/internal/devices"
	"ezline/internal/logger"
	"ezline/internal/models"
	"fmt"
	"strings"
	"sync"
	"time"
)

// AggregationManager управляет процессом агрегации
type AggregationManager struct {
	db          *db.Database
	camera      *devices.Camera
	running     bool
	mu          sync.Mutex
	cancelFunc  context.CancelFunc
	noReadValue string
	logger      logger.Logger

	// Дополнительные поля для агрегации
	currentTaskID string
	currentTask   *models.AggregationTask
	ticker        *time.Ticker
}

// NewAggregationManager создает новый менеджер агрегации
func NewAggregationManager(
	database *db.Database,
	cameraAddress string,
	cameraScanCommand string,
	cameraAnswerNoRead string,
	log logger.Logger,
) *AggregationManager {
	camera := devices.NewCamera(cameraAddress, cameraScanCommand)

	return &AggregationManager{
		db:          database,
		camera:      camera,
		running:     false,
		noReadValue: cameraAnswerNoRead,
		logger:      log.WithFields(logger.Field{Key: "component", Value: "aggregation"}),
	}
}

// SetTaskID устанавливает ID задачи агрегации для запуска
func (m *AggregationManager) SetTaskID(taskID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.currentTaskID = taskID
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

	// Отменяем контекст
	if m.cancelFunc != nil {
		m.cancelFunc()
		m.cancelFunc = nil
	}

	// Останавливаем тикер
	if m.ticker != nil {
		m.ticker.Stop()
		m.ticker = nil
	}

	// Отключаемся от камеры
	if err := m.camera.Disconnect(); err != nil {
		m.logger.Errorf("Ошибка при отключении от камеры: %v", err)
	}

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

	expectedCount := m.currentTask.L00Per01
	actualCount := len(codes)

	m.logger.Infof("Проверка количества кодов: получено %d, ожидается %d", actualCount, expectedCount)

	// Проверяем количество кодов
	if actualCount < expectedCount {
		m.logger.Infof("Недостаточно кодов: %d < %d, игнорируем", actualCount, expectedCount)
		return nil
	}

	if actualCount > expectedCount {
		m.logger.Infof("Слишком много кодов: %d > %d, игнорируем", actualCount, expectedCount)
		return nil
	}

	// Точное количество - выполняем агрегацию L01
	m.logger.Infof("✅ Правильное количество кодов (%d), выполняем агрегацию L01", actualCount)
	return m.performL01Aggregation(codes)
}

// performL01Aggregation выполняет агрегацию уровня L01 (коробка)
func (m *AggregationManager) performL01Aggregation(codes []string) error {
	m.logger.Infof("🔗 Начинаем агрегацию L01 для кодов: %v", codes)

	// TODO: Следующие шаги (пункт 3 - работа с БД):
	// 1. Проверить что коды существуют в БД для текущей задачи
	// 2. Проверить что статус кодов = "pending"
	// 3. Получить доступный код L01
	// 4. Привязать коды к L01
	// 5. Обновить статусы кодов на "used"
	// 6. Печатать этикетку L01

	m.logger.Infof("✅ Агрегация L01 выполнена (пока заглушка)")
	return nil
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
