// internal/devices/printer.go
package devices

import (
	"fmt"
	"net"
	"sync"
	"time"
)

// NetworkPrinter represents a network-connected printer.
type NetworkPrinter struct {
	address  string
	conn     net.Conn
	mu       sync.Mutex
	isClosed bool
}

// NewNetworkPrinter creates a new instance of a network printer.
func NewNetworkPrinter(address string) *NetworkPrinter {
	return &NetworkPrinter{
		address:  address,
		isClosed: true, // Изначально соединение закрыто
	}
}

// Connect establishes a connection to the printer.
func (p *NetworkPrinter) Connect() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.conn != nil && !p.isClosed {
		// Already connected and connection is presumed to be healthy
		return nil
	}

	// If there's an old connection object, close it before dialing anew.
	if p.conn != nil {
		p.conn.Close()
		p.conn = nil // Clear out the old connection
	}
	p.isClosed = true // Mark as closed before attempting to connect

	conn, err := net.DialTimeout("tcp", p.address, 5*time.Second)
	if err != nil {
		return fmt.Errorf("не удалось подключиться к принтеру (%s): %w", p.address, err)
	}

	p.conn = conn
	p.isClosed = false
	// fmt.Printf("Установлено соединение с принтером: %s\n", p.address) // Для отладки
	return nil
}

// Print sends data to the printer.
func (p *NetworkPrinter) Print(data string) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.isClosed || p.conn == nil {
		return fmt.Errorf("соединение с принтером (%s) не установлено или было закрыто. Вызовите Connect()", p.address)
	}

	_, err := p.conn.Write([]byte(data))
	if err != nil {
		// An error during write implies the connection is no longer valid.
		p.closeConnectionUnlocked() // Закрываем "сломанное" соединение
		return fmt.Errorf("ошибка отправки данных на принтер (%s): %w", p.address, err)
	}
	// fmt.Printf("Данные отправлены на принтер %s: %s\n", p.address, data) // Для отладки
	return nil
}

// Close terminates the connection to the printer.
func (p *NetworkPrinter) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.closeConnectionUnlocked()
}

// GetAddress returns the printer's network address.
func (p *NetworkPrinter) GetAddress() string {
	return p.address
}

// closeConnectionUnlocked closes the connection, assuming the mutex is already held.
// It also resets the connection and status.
func (p *NetworkPrinter) closeConnectionUnlocked() error {
	var err error
	if p.conn != nil {
		// fmt.Printf("Закрытие соединения с принтером: %s\n", p.address) // Для отладки
		err = p.conn.Close()
		p.conn = nil // Важно обнулить, чтобы Print не пытался использовать закрытое соединение
	}
	p.isClosed = true // В любом случае пометить как закрытое
	if err != nil {
		return fmt.Errorf("ошибка закрытия соединения с принтером (%s): %w", p.address, err)
	}
	return nil
}
