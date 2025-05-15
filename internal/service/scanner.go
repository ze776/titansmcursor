package service

import (
	"context"
	"filemarker/internal/db"
	"filemarker/internal/devices"
	"filemarker/internal/models"
	"log"
	"sync"
	"time"
)

// ScanResult представляет результат сканирования
type ScanResult struct {
	Code      string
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
	sensorAddress     uint16
	rejectorAddress   uint16
	scanDelay         time.Duration // Добавлено это поле
	rejectionDuration time.Duration // Добавлено это поле
}

// NewScannerManager создает новый менеджер сканирования
func NewScannerManager(
	database *db.Database,
	cameraAddress string,
	cameraScanCommand string,
	plcAddress string,
	sensorAddress uint16,
	rejectorAddress uint16,
	scanDelay int,
	rejectionDuration int,
) *ScannerManager {
	camera := devices.NewCamera(cameraAddress, cameraScanCommand)
	plc := devices.NewPLC(plcAddress)

	return &ScannerManager{
		db:                database,
		camera:            camera,
		plc:               plc,
		running:           false,
		sensorAddress:     sensorAddress,
		rejectorAddress:   rejectorAddress,
		scanDelay:         time.Duration(scanDelay) * time.Millisecond,
		rejectionDuration: time.Duration(rejectionDuration) * time.Millisecond,
	}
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
		log.Printf("Ошибка при отключении от камеры: %v", err)
	}

	if err := m.plc.Disconnect(); err != nil {
		log.Printf("Ошибка при отключении от ПЛК: %v", err)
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

// setLastScan устанавливает результат последнего сканирования
func (m *ScannerManager) setLastScan(result *ScanResult) {
	m.lastScanMu.Lock()
	defer m.lastScanMu.Unlock()
	m.lastScan = result
}

// scanLoop выполняет цикл сканирования
func (m *ScannerManager) scanLoop(ctx context.Context, taskID string) {
	log.Println("Запущен процесс сканирования для задания:", taskID)

	// Канал для отбраковки
	rejectionChan := make(chan string, 10)

	// Запускаем обработчик отбраковки
	go m.rejectionLoop(ctx, rejectionChan)

	// Основной цикл сканирования
	for {
		select {
		case <-ctx.Done():
			// Контекст отменен, завершаем работу
			log.Println("Процесс сканирования остановлен")
			return
		default:
			// Проверяем датчик продукта
			sensorActive, err := m.plc.ReadSensor(m.sensorAddress)
			if err != nil {
				log.Printf("Ошибка при чтении датчика: %v", err)
				time.Sleep(100 * time.Millisecond)
				continue
			}

			// Если датчик не активен, пропускаем итерацию
			if !sensorActive {
				time.Sleep(100 * time.Millisecond)
				continue
			}
			time.Sleep(45 * time.Millisecond)

			// Сканируем код
			code, err := m.camera.Scan()
			if err != nil {
				log.Printf("Ошибка при сканировании: %v", err)
				// Отправляем на отбраковку
				rejectionChan <- ""
				continue
			}

			// Проверяем валидность кода
			if code == "" || code == "NoRead" {
				log.Println("Код не распознан")
				// Отправляем на отбраковку
				rejectionChan <- ""
				continue
			}

			// Проверяем длину кода (должна быть 31 символ для DataMatrix)
			if len(code) != 31 {
				log.Printf("Некорректная длина кода: %d", len(code))
				// Отправляем на отбраковку
				rejectionChan <- code
				continue
			}

			// Получаем код из базы данных
			dbCodes, err := m.db.GetCodesByValue(taskID, code)
			if err != nil {
				log.Printf("Ошибка при получении кода из БД: %v", err)
				// Отправляем на отбраковку
				rejectionChan <- code
				continue
			}

			// Если код не найден в базе
			if len(dbCodes) == 0 {
				log.Printf("Код не найден в задании: %s", code)
				// Отправляем на отбраковку
				rejectionChan <- code

				// Сохраняем результат сканирования
				m.setLastScan(&ScanResult{
					Code:      code,
					Status:    models.CodeStatusRejected,
					Timestamp: time.Now(),
				})
				continue
			}

			// Получаем код из базы
			dbCode := dbCodes[0]

			// Если код уже отсканирован
			if dbCode.Status == models.CodeStatusScanned {
				log.Printf("Код уже отсканирован: %s", code)
				// Отправляем на отбраковку
				rejectionChan <- code

				// Сохраняем результат сканирования
				m.setLastScan(&ScanResult{
					Code:      code,
					Status:    models.CodeStatusRejected,
					Timestamp: time.Now(),
				})
				continue
			}

			// Обновляем статус кода в базе данных
			if err := m.db.UpdateCodeStatus(taskID, code, models.CodeStatusScanned, time.Now()); err != nil {
				log.Printf("Ошибка при обновлении статуса кода: %v", err)
				// Отправляем на отбраковку
				rejectionChan <- code
				continue
			}

			// Обновляем счетчик отсканированных кодов в задании
			if err := m.db.IncrementScannedCount(taskID); err != nil {
				log.Printf("Ошибка при обновлении счетчика: %v", err)
			}

			// Сохраняем результат сканирования
			m.setLastScan(&ScanResult{
				Code:      code,
				Status:    models.CodeStatusScanned,
				Timestamp: time.Now(),
			})

			log.Printf("Успешно отсканирован код: %s", code)

			// Даем небольшую паузу перед следующим сканированием
			time.Sleep(50 * time.Millisecond)
		}
	}
}

// rejectionLoop обрабатывает отбраковку
func (m *ScannerManager) rejectionLoop(ctx context.Context, rejectionChan <-chan string) {
	log.Println("Запущен процесс отбраковки")

	for {
		select {
		case <-ctx.Done():
			// Контекст отменен, завершаем работу
			log.Println("Процесс отбраковки остановлен")
			return
		case code := <-rejectionChan:
			// Активируем отбраковщик
			if err := m.plc.ActivateRejector(m.rejectorAddress); err != nil {
				log.Printf("Ошибка при активации отбраковщика: %v", err)
				continue
			}

			// Ждем некоторое время
			time.Sleep(100 * time.Millisecond)

			// Деактивируем отбраковщик
			if err := m.plc.DeactivateRejector(m.rejectorAddress); err != nil {
				log.Printf("Ошибка при деактивации отбраковщика: %v", err)
			}

			// Если код не пустой, обновляем статус кода в базе
			if code != "" {
				activeTaskID, err := m.db.GetActiveTask()
				if err != nil {
					log.Printf("Ошибка при получении активного задания: %v", err)
					continue
				}

				if activeTaskID != "" {
					if err := m.db.UpdateCodeStatus(activeTaskID, code, models.CodeStatusRejected, time.Now()); err != nil {
						log.Printf("Ошибка при обновлении статуса кода: %v", err)
					}

					// Обновляем счетчик отбракованных кодов в задании
					if err := m.db.IncrementRejectedCount(activeTaskID); err != nil {
						log.Printf("Ошибка при обновлении счетчика: %v", err)
					}
				}
			}

			log.Printf("Отбракован код: %s", code)
		}
	}
}
