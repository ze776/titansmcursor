// internal/devices/interfaces.go
package devices

// ModbusClient представляет интерфейс для работы с Modbus-устройствами
type ModbusClient interface {
	// ReadDiscreteInputs читает дискретные входы
	ReadDiscreteInputs(address, quantity uint16) ([]byte, error)

	// ReadCoils читает катушки (coils)
	ReadCoils(address, quantity uint16) ([]byte, error)

	// WriteSingleCoil записывает значение в один дискретный выход
	WriteSingleCoil(address, value uint16) ([]byte, error)

	// WriteSingleRegister записывает значение в один регистр
	WriteSingleRegister(address, value uint16) ([]byte, error)
}
