// internal/devices/plc.go
package devices

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/goburrow/modbus"
)

const (
	// ConnectionTimeout время ожидания ответа от PLC
	ConnectionTimeout = 10 * time.Second

	// ModbusCoilOn значение включения выхода Modbus (0xFF00)
	ModbusCoilOn = uint16(0xFF00)

	// ModbusCoilOff значение выключения выхода Modbus (0x0000)
	ModbusCoilOff = uint16(0x0000)

	// RejectorActivate значение для активации отбраковщика
	RejectorActivate = uint16(0xFF00)

	// RejectorDeactivate значение для деактивации отбраковщика
	RejectorDeactivate = uint16(0x0000)

	// SensorBitMask маска для чтения состояния датчика
	SensorBitMask = 1

	// QuantityOneRegister количество регистров для чтения (1 регистр)
	QuantityOneRegister = 1

	// ReconnectDelay задержка перед попыткой переподключения
	ReconnectDelay = 2 * time.Second
)

// PLC представляет Modbus TCP клиент для ПЛК
type PLC struct {
	address string
	client  ModbusClient
	handler *modbus.TCPClientHandler
}

// NewPLC создает новый клиент для ПЛК
func NewPLC(address string) *PLC {
	return &PLC{
		address: address,
	}
}

// Connect устанавливает соединение с ПЛК
func (p *PLC) Connect() error {
	handler := modbus.NewTCPClientHandler(p.address)
	handler.Timeout = ConnectionTimeout

	if err := handler.Connect(); err != nil {
		return fmt.Errorf("ошибка подключения к ПЛК: %w", err)
	}

	p.handler = handler
	p.client = modbus.NewClient(handler)
	return nil
}

// Disconnect закрывает соединение с ПЛК
func (p *PLC) Disconnect() error {
	if p.handler != nil {
		err := p.handler.Close()
		p.handler = nil
		return err
	}
	return nil
}

// ReadSensor читает состояние датчика продукта
func (p *PLC) ReadSensor(address uint16) (bool, error) {
	if p.client == nil {
		return false, fmt.Errorf("нет соединения с ПЛК")
	}

	// Читаем катушки (coils) вместо discrete inputs
	// так как датчик после фильтра времени записывается в coil
	results, err := p.client.ReadCoils(address, QuantityOneRegister)
	if err != nil {
		return false, fmt.Errorf("ошибка чтения датчика: %w", err)
	}

	// Проверяем, что получили хотя бы 1 байт
	if len(results) < 1 {
		return false, fmt.Errorf("неверный формат ответа от ПЛК")
	}

	// Проверяем состояние бита
	return results[0]&SensorBitMask == SensorBitMask, nil
}

// ActivateRejector активирует отбраковщик
func (p *PLC) ActivateRejector(address uint16) error {

	if p.client == nil {
		return fmt.Errorf("нет соединения с ПЛК")
	}

	// Записываем в coil значение активации (импульсное управление)
	_, err := p.client.WriteSingleCoil(address, RejectorActivate)
	if err != nil {
		return fmt.Errorf("ошибка активации отбраковщика: %w", err)
	}

	return nil
}

// DeactivateRejector деактивирует отбраковщик
func (p *PLC) DeactivateRejector(address uint16) error {
	if p.client == nil {
		return fmt.Errorf("нет соединения с ПЛК")
	}

	// Записываем в coil значение деактивации (импульсное управление)
	_, err := p.client.WriteSingleCoil(address, RejectorDeactivate)
	if err != nil {
		return fmt.Errorf("ошибка деактивации отбраковщика: %w", err)
	}

	return nil
}

// MonitorSensor запускает асинхронный мониторинг датчика
func (p *PLC) MonitorSensor(ctx context.Context, address uint16, interval time.Duration, events chan bool) error {
	if p.client == nil {
		return fmt.Errorf("нет соединения с ПЛК")
	}

	// Запускаем горутину для мониторинга
	go func() {
		var prevState bool = false
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				log.Println("Мониторинг датчика остановлен")
				return
			case <-ticker.C:
				// Читаем состояние датчика из coils
				results, err := p.client.ReadCoils(address, QuantityOneRegister)
				if err != nil {
					log.Printf("Ошибка чтения датчика: %v", err)

					// При критических ошибках пробуем переподключиться
					if isNetworkError(err) {
						log.Println("Попытка переподключения к ПЛК...")
						if reconnectErr := p.reconnect(); reconnectErr != nil {
							log.Printf("Ошибка переподключения: %v", reconnectErr)
						} else {
							log.Println("Переподключение к ПЛК успешно")
						}
					}

					time.Sleep(ReconnectDelay)
					continue
				}

				// Проверяем, что получили хотя бы 1 байт
				if len(results) < 1 {
					log.Printf("Неверный формат ответа от ПЛК")
					continue
				}

				// Определяем текущее состояние
				currentState := results[0]&SensorBitMask == SensorBitMask

				// Отправляем событие только при переднем фронте
				if !prevState && currentState {
					select {
					case events <- true:
						// Событие успешно отправлено
					default:
						// Канал заблокирован, пропускаем событие
						log.Println("Канал событий заблокирован, пропускаем событие")
					}
				}

				// Обновляем предыдущее состояние
				prevState = currentState
			}
		}
	}()

	return nil
}

// isNetworkError проверяет является ли ошибка сетевой
func isNetworkError(err error) bool {
	errStr := err.Error()
	return strings.Contains(errStr, "timeout") ||
		strings.Contains(errStr, "connection") ||
		strings.Contains(errStr, "network")
}

// reconnect переподключается к ПЛК
func (p *PLC) reconnect() error {
	// Закрываем старое соединение
	if p.handler != nil {
		p.handler.Close()
	}

	// Создаем новое соединение
	return p.Connect()
}
