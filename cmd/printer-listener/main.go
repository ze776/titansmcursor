package main

import (
	"bufio"
	"fmt"
	"net"
	"time"

	"ezline/internal/config"
)

func main() {
	fmt.Println("=== УТИЛИТА ПРОСЛУШИВАНИЯ ПРИНТЕРА ===")

	// Загружаем конфигурацию
	cfg, err := config.LoadConfig("config.json")
	if err != nil {
		fmt.Printf("❌ Ошибка загрузки конфигурации: %v\n", err)
		return
	}

	fmt.Printf("🎧 Прослушивание принтера %s\n", cfg.PrinterAddress)
	fmt.Println("Нажмите Ctrl+C для остановки\n")

	// Подключаемся к принтеру для прослушивания
	conn, err := net.Dial("tcp", cfg.PrinterAddress)
	if err != nil {
		fmt.Printf("❌ Ошибка подключения к принтеру: %v\n", err)
		return
	}
	defer conn.Close()

	fmt.Println("✅ Подключение установлено")
	fmt.Println("👂 Слушаю ответы принтера...\n")

	reader := bufio.NewReader(conn)

	for {
		// Устанавливаем таймаут для чтения
		conn.SetReadDeadline(time.Now().Add(100 * time.Millisecond))

		data, err := reader.ReadString('\n')
		if err != nil {
			// Игнорируем ошибки таймаута
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				continue
			}
			// Другие ошибки
			if err.Error() != "EOF" {
				fmt.Printf("⚠️ Ошибка чтения: %v\n", err)
			}
			continue
		}

		if data != "" {
			timestamp := time.Now().Format("15:04:05")
			fmt.Printf("[%s] 📢 ОТВЕТ ПРИНТЕРА: %q\n", timestamp, data)
		}
	}
}
