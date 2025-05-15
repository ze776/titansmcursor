// internal/devices/plc.go
package devices

import (
	"fmt"
	"github.com/goburrow/modbus"
	"time"
)

// PLC представляет Modbus TCP клиент для ПЛК
type PLC struct {
	address string
	client  modbus.Client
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
	handler.Timeout = 5 * time.Second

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

	// Читаем входы
	results, err := p.client.ReadDiscreteInputs(address, 1)
	if err != nil {
		return false, fmt.Errorf("ошибка чтения датчика: %w", err)
	}

	// Проверяем, что получили хотя бы 1 байт
	if len(results) < 1 {
		return false, fmt.Errorf("неверный формат ответа от ПЛК")
	}

	// Проверяем состояние бита
	return results[0]&1 == 1, nil
}

// ActivateRejector активирует отбраковщик
func (p *PLC) ActivateRejector(address uint16) error {
	if p.client == nil {
		return fmt.Errorf("нет соединения с ПЛК")
	}

	// Записываем в выход значение 1
	_, err := p.client.WriteSingleCoil(address, 0xFF00)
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

	// Записываем в выход значение 0
	_, err := p.client.WriteSingleCoil(address, 0x0000)
	if err != nil {
		return fmt.Errorf("ошибка деактивации отбраковщика: %w", err)
	}

	return nil
}
