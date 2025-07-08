package main

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"sync"
	"time"

	"ezline/internal/config"
	"ezline/internal/devices"
)

// listenPrinterPort прослушивает порт принтера и выводит ответы
func listenPrinterPort(address string, stopChan <-chan struct{}, wg *sync.WaitGroup) {
	defer wg.Done()

	fmt.Printf("🎧 Запуск прослушивания порта принтера %s...\n", address)

	conn, err := net.Dial("tcp", address)
	if err != nil {
		fmt.Printf("❌ Ошибка подключения для прослушивания: %v\n", err)
		return
	}
	defer conn.Close()

	fmt.Println("✅ Подключение для прослушивания установлено")

	reader := bufio.NewReader(conn)

	for {
		select {
		case <-stopChan:
			fmt.Println("🛑 Остановка прослушивания порта принтера")
			return
		default:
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
				fmt.Printf("📢 ОТВЕТ ПРИНТЕРА: %q\n", data)
			}
		}
	}
}

func main() {
	fmt.Println("=== ПРОСТОЙ ТЕСТ ЗАГРУЗКИ ШАБЛОНА TSC ===")

	// Загружаем конфигурацию
	cfg, err := config.LoadConfig("config.json")
	if err != nil {
		fmt.Printf("❌ Ошибка загрузки конфигурации: %v\n", err)
		return
	}

	// Создаем канал для остановки прослушивания и WaitGroup
	stopChan := make(chan struct{})
	var wg sync.WaitGroup

	// Запускаем прослушивание порта принтера в отдельной горутине
	wg.Add(1)
	go listenPrinterPort(cfg.PrinterAddress, stopChan, &wg)

	// Ждем немного, чтобы прослушивание запустилось
	time.Sleep(500 * time.Millisecond)

	// Создаем принтер
	printer := devices.NewNetworkPrinter(cfg.PrinterAddress)

	// Подключаемся к принтеру
	fmt.Printf("🔌 Подключение к принтеру %s...\n", cfg.PrinterAddress)
	if err := printer.Connect(); err != nil {
		fmt.Printf("❌ Ошибка подключения к принтеру: %v\n", err)
		// Останавливаем прослушивание
		close(stopChan)
		wg.Wait()
		return
	}
	defer func() {
		printer.Close()
		// Останавливаем прослушивание
		close(stopChan)
		wg.Wait()
	}()

	fmt.Println("✅ Принтер подключен")

	// Читаем простой шаблон
	fmt.Println("\n📄 Читаем шаблон...")
	templateData, err := os.ReadFile("templates/simple_test.bas")
	if err != nil {
		fmt.Printf("❌ Ошибка чтения шаблона: %v\n", err)
		return
	}

	fmt.Printf("✅ Шаблон прочитан (%d байт)\n", len(templateData))

	// Показываем содержимое шаблона
	fmt.Println("\n=== СОДЕРЖИМОЕ ШАБЛОНА ===")
	fmt.Print(string(templateData))
	fmt.Println("=========================")

	// Загружаем шаблон в принтер
	fmt.Println("\n📥 Загружаем шаблон в принтер...")
	templateName := "SIMPLE_TEST"

	// Формируем команду DOWNLOAD
	downloadCommand := fmt.Sprintf("DOWNLOAD \"%s.BAS\"\n%s\nEOP\n", templateName, string(templateData))

	fmt.Println("\n=== КОМАНДА DOWNLOAD ===")
	fmt.Print(downloadCommand)
	fmt.Println("========================")

	// Отправляем команду
	if err := printer.Print(downloadCommand); err != nil {
		fmt.Printf("❌ Ошибка отправки команды DOWNLOAD: %v\n", err)
		return
	}

	fmt.Println("✅ Команда DOWNLOAD отправлена")

	// Ждем ответа принтера
	fmt.Println("⏳ Ждем ответа принтера (2 секунды)...")
	time.Sleep(2 * time.Second)

	// Пробуем запустить шаблон
	fmt.Println("\n🏃 Пробуем запустить шаблон...")

	// Задаем значение переменной A$
	username := "Евгений"

	// Формируем команду RUN с передачей переменной A$
	runCommand := fmt.Sprintf("%s %s\n", templateName, "2")

	fmt.Printf("Команда RUN: %s", runCommand)

	if err := printer.Print(runCommand); err != nil {
		fmt.Printf("❌ Ошибка запуска шаблона: %v\n", err)
		return
	}

	fmt.Println("✅ Команда RUN отправлена")
	fmt.Printf("📝 Переменная A$ = \"%s\"\n", username)

	// Ждем ответа принтера на команду RUN
	fmt.Println("⏳ Ждем ответа принтера (2 секунды)...")
	time.Sleep(2 * time.Second)

	fmt.Println("\n🎉 Тест завершен! Проверьте принтер.")
}
