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

// ScanResult представляет результат сканирования
type ScanResult struct {
	Code      string
	Status    string
	Timestamp time.Time
}

// RejectedCode представляет отклоненный код с причиной
type RejectedCode struct {
	Code      string
	Reason    string
	Status    string
	Timestamp time.Time
}

// ScannerManager управляет процессом сканирования
type ScannerManager struct {
	db                *db.Database
	camera            *devices.Camera
	plc               *devices.PLC
	running           bool
	mu                sync.Mutex
	cancelFunc        context.CancelFunc
	lastScanMu        sync.RWMutex
	lastScan          *ScanResult
	rejectedCodesMu   sync.RWMutex
	rejectedCodes     []*RejectedCode
	maxRejectedCodes  int
	noReadValue       string
	sensorAddress     uint16
	rejectorAddress   uint16
	greenLampAddress  uint16
	redLampAddress    uint16
	scanDelay         time.Duration
	rejectionDuration time.Duration
	rejectorDelay     time.Duration
	logger            logger.Logger
	settingsManager   *SettingsManager
	settingsMu        sync.RWMutex
}

// NewScannerManager создает новый менеджер сканирования
func NewScannerManager(
	database *db.Database,
	cameraAddress string,
	cameraScanCommand string,
	cameraAnswerNoRead string,
	plcAddress string,
	sensorAddress uint16,
	rejectorAddress uint16,
	greenLampAddress uint16,
	redLampAddress uint16,
	settingsMgr *SettingsManager,
	log logger.Logger,
) *ScannerManager {
	camera := devices.NewCamera(cameraAddress, cameraScanCommand)
	plc := devices.NewPLC(plcAddress)
	currentSettings := settingsMgr.Get()

	sm := &ScannerManager{
		db:                database,
		camera:            camera,
		plc:               plc,
		running:           false,
		rejectedCodes:     make([]*RejectedCode, 0),
		maxRejectedCodes:  10,
		noReadValue:       cameraAnswerNoRead,
		sensorAddress:     sensorAddress,
		rejectorAddress:   rejectorAddress,
		greenLampAddress:  greenLampAddress,
		redLampAddress:    redLampAddress,
		scanDelay:         time.Duration(currentSettings.ScanInterval) * time.Millisecond,
		rejectorDelay:     time.Duration(currentSettings.DelayBeforeReject) * time.Millisecond,
		rejectionDuration: time.Duration(currentSettings.RejectDuration) * time.Millisecond,
		settingsManager:   settingsMgr,
		logger:            log.WithFields(logger.Field{Key: "component", Value: "scanner"}),
	}
	go sm.watchSettingsChanges()
	return sm
}

// watchSettingsChanges отслеживает изменения настроек и обновляет ScannerManager
func (m *ScannerManager) watchSettingsChanges() {
	updateChan := m.settingsManager.Subscribe()
	m.logger.Info("ScannerManager: запущено отслеживание изменений настроек.")
	for {
		<-updateChan
		m.logger.Info("ScannerManager: обнаружено изменение настроек, обновляем параметры...")

		newSettings := m.settingsManager.Get()

		m.settingsMu.Lock()
		m.scanDelay = time.Duration(newSettings.ScanInterval) * time.Millisecond
		m.rejectorDelay = time.Duration(newSettings.DelayBeforeReject) * time.Millisecond
		m.rejectionDuration = time.Duration(newSettings.RejectDuration) * time.Millisecond
		m.settingsMu.Unlock()

		m.logger.Infof("ScannerManager: параметры обновлены: scanDelay=%v, rejectorDelay=%v, rejectionDuration=%v", m.scanDelay, m.rejectorDelay, m.rejectionDuration)
	}
}

// getScanDelay безопасно возвращает текущую задержку сканирования
func (m *ScannerManager) getScanDelay() time.Duration {
	m.settingsMu.RLock()
	defer m.settingsMu.RUnlock()
	return m.scanDelay
}

// getRejectorDelay безопасно возвращает текущую задержку отбраковки
func (m *ScannerManager) getRejectorDelay() time.Duration {
	m.settingsMu.RLock()
	defer m.settingsMu.RUnlock()
	return m.rejectorDelay
}

// getRejectionDuration безопасно возвращает текущую длительность отбраковки
func (m *ScannerManager) getRejectionDuration() time.Duration {
	m.settingsMu.RLock()
	defer m.settingsMu.RUnlock()
	return m.rejectionDuration
}

// Start запускает процесс сканирования
func (m *ScannerManager) Start() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.running {
		return nil // Уже запущен
	}

	// Проверяем, есть ли активное задание
	activeTaskID, err := m.db.GetActiveTask()
	if err != nil {
		return err
	}

	if activeTaskID == "" {
		return nil // Нет активного задания
	}

	// Подключаемся к устройствам
	if err := m.camera.Connect(); err != nil {
		return err
	}

	if err := m.plc.Connect(); err != nil {
		m.camera.Disconnect()
		return err
	}

	// Создаем контекст с возможностью отмены
	ctx, cancel := context.WithCancel(context.Background())
	m.cancelFunc = cancel

	// Запускаем процесс сканирования в отдельной горутине
	go m.scanLoop(ctx, activeTaskID)
	m.logger.Info("Сканирование запущено")
	m.running = true
	return nil
}

// Stop останавливает процесс сканирования
func (m *ScannerManager) Stop() error {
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

	// Отключаемся от устройств
	if err := m.camera.Disconnect(); err != nil {
		m.logger.Errorf("Ошибка при отключении от камеры: %v", err)
	}

	if err := m.plc.Disconnect(); err != nil {
		m.logger.Errorf("Ошибка при отключении от ПЛК: %v", err)
	}

	m.running = false
	return nil
}

// IsRunning возвращает текущее состояние сканирования
func (m *ScannerManager) IsRunning() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.running
}

// GetLastScan возвращает результат последнего сканирования
func (m *ScannerManager) GetLastScan() *ScanResult {
	m.lastScanMu.RLock()
	defer m.lastScanMu.RUnlock()
	return m.lastScan
}

// GetRejectedCodes возвращает список проблемных кодов
func (m *ScannerManager) GetRejectedCodes() []*RejectedCode {
	m.rejectedCodesMu.RLock()
	defer m.rejectedCodesMu.RUnlock()

	// Возвращаем копию слайса
	result := make([]*RejectedCode, len(m.rejectedCodes))
	copy(result, m.rejectedCodes)
	return result
}

// addRejectedCode добавляет проблемный код в список
func (m *ScannerManager) addRejectedCode(code, reason, status string) {
	m.rejectedCodesMu.Lock()
	defer m.rejectedCodesMu.Unlock()

	rejectedCode := &RejectedCode{
		Code:      code,
		Reason:    reason,
		Status:    status,
		Timestamp: time.Now(),
	}

	// Добавляем в начало списка
	m.rejectedCodes = append([]*RejectedCode{rejectedCode}, m.rejectedCodes...)

	// Ограничиваем размер списка
	if len(m.rejectedCodes) > m.maxRejectedCodes {
		m.rejectedCodes = m.rejectedCodes[:m.maxRejectedCodes]
	}
}

// setLastScan устанавливает результат последнего сканирования
func (m *ScannerManager) setLastScan(result *ScanResult) {
	m.lastScanMu.Lock()
	defer m.lastScanMu.Unlock()
	m.lastScan = result
}

// scanLoop выполняет основной цикл сканирования
func (m *ScannerManager) scanLoop(ctx context.Context, taskID string) {
	// Канал для отбраковки
	rejectionChan := make(chan *models.Product, 100)

	// Канал для событий датчика
	sensorEvents := make(chan bool, 10)

	// Запускаем горутину для отбраковки
	go m.rejectionLoop(ctx, rejectionChan)

	// Запускаем мониторинг датчика
	if err := m.plc.MonitorCoil(ctx, m.sensorAddress, 5*time.Millisecond, sensorEvents); err != nil {
		m.logger.Errorf("Ошибка при запуске мониторинга датчика: %v", err)
		return
	}

	// Обрабатываем события датчика
	for {
		select {
		case <-ctx.Done():
			return
		case <-sensorEvents:
			// Обрабатываем срабатывание датчика
			m.processSensorEvent(taskID, rejectionChan)
		}
	}
}

// processSensorEvent обрабатывает событие срабатывания датчика
func (m *ScannerManager) processSensorEvent(taskID string, rejectionChan chan<- *models.Product) {
	// Создаем продукт сразу при срабатывании датчика с текущим временем
	detectionTime := time.Now()
	product := models.NewProduct("", taskID)
	product.ScannedAt = detectionTime // Время обнаружения датчиком

	// Даем небольшую задержку для стабилизации
	time.Sleep(m.getScanDelay())

	// Сканируем код
	code, err := m.camera.Scan()
	if err != nil {
		m.logger.Errorf("Ошибка при сканировании: %v", err)
		// Добавляем в список проблемных кодов
		m.addRejectedCode("", "Ошибка сканирования", models.ProductStatusInvalid)
		// Отправляем на отбраковку (код пустой, время уже установлено)
		product.MarkAsInvalid()
		rejectionChan <- product
		return
	}

	// Устанавливаем код сразу как получили от камеры
	product.Code = code
	m.logger.Infof("Получен код от камеры: '%s' (длина: %d)", code, len(code))

	// Удаляем символ GS (ASCII 29) из отсканированного кода
	product.Code = strings.ReplaceAll(product.Code, "\x1d", "")
	m.logger.Infof("Код после удаления GS: '%s' (длина: %d)", product.Code, len(product.Code))

	// Проверяем валидность кода
	if code == "" || code == m.noReadValue {
		m.logger.Info("Код не распознан")
		// Добавляем в список проблемных кодов
		m.addRejectedCode(product.Code, "Код не распознан", models.ProductStatusInvalid)
		product.MarkAsInvalid()
		rejectionChan <- product
		return
	}

	// Проверяем длину кода (должна быть 30 символов для DataMatrix без GS)
	if len(product.Code) != 30 {
		m.logger.Errorf("Некорректная длина кода: %d", len(product.Code))
		// Добавляем в список проблемных кодов
		m.addRejectedCode(product.Code, fmt.Sprintf("Некорректная длина: %d символов", len(product.Code)), models.ProductStatusInvalid)
		product.MarkAsInvalid()
		rejectionChan <- product
		return
	}

	// Получаем код из базы данных (без нормализации)
	m.logger.Infof("Ищем код в базе данных: '%s'", product.Code)
	dbCodes, err := m.db.GetCodesByValue(taskID, product.Code)
	if err != nil {
		m.logger.Errorf("Ошибка при получении кода из БД: %v", err)
		// Добавляем в список проблемных кодов
		m.addRejectedCode(product.Code, "Ошибка БД", models.ProductStatusInvalid)
		product.MarkAsInvalid()
		rejectionChan <- product
		return
	}

	// Если код не найден в базе
	if len(dbCodes) == 0 {
		m.logger.Errorf("Код не найден в базе: '%s'", product.Code)
		// Добавляем в список проблемных кодов
		m.addRejectedCode(product.Code, "Код не найден в базе", models.ProductStatusInvalid)
		product.MarkAsInvalid()
		rejectionChan <- product
		return
	}

	m.logger.Infof("Код найден в базе, текущий статус: %s", dbCodes[0].Status)

	// Проверяем статус кода
	dbCode := dbCodes[0]
	if dbCode.Status != models.CodeStatusNotScanned {
		m.logger.Warnf("Повторное сканирование кода (текущий статус в БД: %s): %s. Отправляется на отбраковку.", dbCode.Status, product.Code)

		// Помечаем продукт как невалидный для UI и добавляем в проблемные
		product.MarkAsInvalid()
		m.addRejectedCode(product.Code, "Код уже сканирован", models.ProductStatusInvalid)

		// Отправляем на физическую отбраковку
		rejectionChan <- product
		return
	}

	// Обновляем статус кода
	if err := m.db.UpdateCodeStatus(taskID, product.Code, models.CodeStatusScanned, time.Now()); err != nil {
		m.logger.Errorf("Ошибка при обновлении статуса кода: %v", err)
		// Добавляем в список проблемных кодов
		m.addRejectedCode(product.Code, "Ошибка обновления БД", models.ProductStatusInvalid)
		product.MarkAsInvalid()
		rejectionChan <- product
		return
	}

	// Обновляем счетчик отсканированных кодов
	if err := m.db.IncrementScannedCount(taskID); err != nil {
		m.logger.Errorf("Ошибка при обновлении счетчика: %v", err)
	}

	// Обновляем последний отсканированный код
	m.setLastScan(&ScanResult{
		Code:      product.Code,
		Status:    models.CodeStatusScanned,
		Timestamp: time.Now(),
	})

	m.logger.Infof("Успешно отсканирован код: %s", product.Code)
	go func() {
		m.plc.ActivateCoil(m.greenLampAddress)
		time.Sleep(200 * time.Millisecond)
		m.plc.DeactivateCoil(m.greenLampAddress)
	}()
	// Успешные коды не отправляем на отбраковку
}

// rejectionLoop обрабатывает отбраковку
func (m *ScannerManager) rejectionLoop(ctx context.Context, rejectionChan <-chan *models.Product) {
	m.logger.Info("Запущен процесс отбраковки")

	for {
		select {
		case <-ctx.Done():
			// Контекст отменен, завершаем работу
			m.logger.Info("Процесс отбраковки остановлен")
			return
		case product := <-rejectionChan:
			go func() {
				m.plc.ActivateCoil(m.redLampAddress)
				time.Sleep(200 * time.Millisecond)
				m.plc.DeactivateCoil(m.redLampAddress)
			}()
			// Вычисляем время отбраковки
			currentRejectorDelay := m.getRejectorDelay()
			rejectionTime := product.ScannedAt.Add(currentRejectorDelay)
			waitDuration := time.Until(rejectionTime)

			// Если нужно ждать, используем таймер
			if waitDuration > 0 {
				select {
				case <-time.After(waitDuration):
				case <-ctx.Done():
					return
				}
			}

			// Активируем отбраковщик
			if err := m.plc.ActivateRejector(m.rejectorAddress); err != nil {
				m.logger.Errorf("Ошибка при активации отбраковщика: %v", err)
				continue
			}

			// Держим отбраковщик активным заданное время
			currentRejectionDuration := m.getRejectionDuration()
			time.Sleep(currentRejectionDuration)

			// Деактивируем отбраковщик
			if err := m.plc.DeactivateRejector(m.rejectorAddress); err != nil {
				m.logger.Errorf("Ошибка при деактивации отбраковщика: %v", err)
			}

			// Если код не пустой, обновляем статус кода в базе
			if product.Code != "" {
				activeTaskID, err := m.db.GetActiveTask()
				if err != nil {
					m.logger.Errorf("Ошибка при получении активного задания: %v", err)
					continue
				}

				if activeTaskID != "" {
					// Закомментировано: не обновляем статус на rejected
					// if err := m.db.UpdateCodeStatus(activeTaskID, product.Code, models.CodeStatusRejected, time.Now()); err != nil {
					// 	m.logger.Errorf("Ошибка при обновлении статуса кода: %v", err)
					// }

					// Закомментировано: не инкрементируем счетчик rejected
					// // Обновляем счетчик отбракованных кодов в задании
					// if err := m.db.IncrementRejectedCount(activeTaskID); err != nil {
					// 	m.logger.Errorf("Ошибка при обновлении счетчика: %v", err)
					// }
				}
			}

			m.logger.Infof("Отбракован код: %s (статус продукта: %s)", product.Code, product.Status)
		}
	}
}
