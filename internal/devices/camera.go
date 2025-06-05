// internal/devices/camera.go
package devices

import (
	"bufio"
	"errors"
	"fmt"
	"log"
	"net"
	"strings"
	"time"
)

// Константы для работы с камерой
const (
	connectTimeout = 5 * time.Second
	readTimeout    = 2 * time.Second
	writeTimeout   = 2 * time.Second
)

// Camera представляет TCP-клиент для камеры
type Camera struct {
	address     string
	scanCommand string
	conn        net.Conn
	reader      *bufio.Reader
}

// NewCamera создает новый клиент для камеры
func NewCamera(address, scanCommand string) *Camera {
	return &Camera{
		address:     address,
		scanCommand: scanCommand,
	}
}

// Connect устанавливает соединение с камерой
func (c *Camera) Connect() error {
	conn, err := net.DialTimeout("tcp", c.address, connectTimeout)
	if err != nil {
		return fmt.Errorf("ошибка подключения к камере: %w", err)
	}

	c.conn = conn
	c.reader = bufio.NewReader(conn)
	return nil
}

// Disconnect закрывает соединение с камерой
func (c *Camera) Disconnect() error {
	if c.conn != nil {
		err := c.conn.Close()
		c.conn = nil
		c.reader = nil
		return err
	}
	return nil
}

// Scan отправляет команду на сканирование и возвращает результат
func (c *Camera) Scan() (string, error) {
	if c.conn == nil {
		return "", errors.New("нет соединения с камерой")
	}

	// Устанавливаем таймаут для записи
	if err := c.conn.SetWriteDeadline(time.Now().Add(writeTimeout)); err != nil {
		return "", fmt.Errorf("ошибка установки таймаута записи: %w", err)
	}

	// Отправляем команду сканирования
	if _, err := c.conn.Write([]byte(c.scanCommand)); err != nil {
		return "", fmt.Errorf("ошибка отправки команды: %w", err)
	}

	// Устанавливаем таймаут для чтения
	if err := c.conn.SetReadDeadline(time.Now().Add(readTimeout)); err != nil {
		return "", fmt.Errorf("ошибка установки таймаута чтения: %w", err)
	}

	// Читаем ответ
	response, err := c.reader.ReadString('\n')
	if err != nil {
		return "", fmt.Errorf("ошибка чтения ответа: %w", err)
	}

	// Убираем символы конца строки
	response = strings.TrimSpace(response)
	log.Println("response", response)

	return response, nil
}
