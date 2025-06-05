package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"ezline/internal/devices"
	"ezline/internal/models"
)

// Config структура для загрузки конфигурации
type Config struct {
	CameraAddress      string `json:"camera_address"`
	CameraScanCommand  string `json:"camera_scan_command"`
	CameraAnswerNoread string `json:"camera_answer_noread"`
	PLCAddress         string `json:"plc_address"`
	PrinterAddress     string `json:"printer_address"`
	SensorAddress      uint16 `json:"sensor_address"`
	RejectorAddress    uint16 `json:"rejector_address"`
	RejectionDuration  int    `json:"rejection_duration"`
}

// loadConfig загружает конфигурацию из файла
func loadConfig() (*Config, error) {
	file, err := os.Open("config.json")
	if err != nil {
		return nil, fmt.Errorf("ошибка открытия файла конфигурации: %w", err)
	}
	defer file.Close()

	var config Config
	decoder := json.NewDecoder(file)
	if err := decoder.Decode(&config); err != nil {
		return nil, fmt.Errorf("ошибка декодирования конфигурации: %w", err)
	}

	return &config, nil
}

// testCamera тестирует работу камеры
func testCamera(config *Config) {
	fmt.Println("\n=== ТЕСТ КАМЕРЫ ===")
	fmt.Printf("Адрес камеры: %s\n", config.CameraAddress)
	fmt.Printf("Команда сканирования: '%s'\n", config.CameraScanCommand)

	camera := devices.NewCamera(config.CameraAddress, config.CameraScanCommand)

	// Подключение
	fmt.Print("Подключение к камере... ")
	if err := camera.Connect(); err != nil {
		fmt.Printf("ОШИБКА: %v\n", err)
		return
	}
	fmt.Println("УСПЕШНО")
	defer camera.Disconnect()

	// Тестовое сканирование
	fmt.Print("Выполнение тестового сканирования... ")
	result, err := camera.Scan()
	if err != nil {
		fmt.Printf("ОШИБКА: %v\n", err)
		return
	}
	fmt.Printf("УСПЕШНО\n")
	fmt.Printf("Результат сканирования: '%s'\n", result)

	if result == config.CameraAnswerNoread {
		fmt.Println("✓ Камера работает (получен ответ 'NoRead')")
	} else {
		fmt.Println("✓ Камера работает (получен код)")
	}
}

// testSensor тестирует работу датчика
func testSensor(config *Config) {
	fmt.Println("\n=== ТЕСТ ДАТЧИКА ===")
	fmt.Printf("Адрес ПЛК: %s\n", config.PLCAddress)
	fmt.Printf("Адрес датчика: %d\n", config.SensorAddress)

	plc := devices.NewPLC(config.PLCAddress)

	// Подключение к ПЛК
	fmt.Print("Подключение к ПЛК... ")
	if err := plc.Connect(); err != nil {
		fmt.Printf("ОШИБКА: %v\n", err)
		return
	}
	fmt.Println("УСПЕШНО")
	defer plc.Disconnect()

	// Тест чтения датчика
	fmt.Print("Чтение состояния датчика (coils)... ")
	sensorState, err := plc.ReadSensor(config.SensorAddress)
	if err != nil {
		fmt.Printf("ОШИБКА: %v\n", err)
		return
	}
	fmt.Printf("УСПЕШНО\n")
	fmt.Printf("Состояние датчика (адрес %d): %t\n", config.SensorAddress, sensorState)

	if sensorState {
		fmt.Println("🟢 Датчик АКТИВЕН (coil включен)")
	} else {
		fmt.Println("🔴 Датчик НЕ АКТИВЕН (coil выключен)")
	}

	// Мониторинг датчика на 10 секунд
	fmt.Println("Мониторинг датчика (coils) на 10 секунд (нажмите любую клавишу для остановки)...")
	fmt.Printf("Адрес для мониторинга: %d\n", config.SensorAddress)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	events := make(chan bool, 10)
	if err := plc.MonitorSensor(ctx, config.SensorAddress, 100*time.Millisecond, events); err != nil {
		fmt.Printf("ОШИБКА запуска мониторинга: %v\n", err)
		return
	}

	// Мониторинг событий
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-events:
				fmt.Printf("🔔 СОБЫТИЕ [%s]: Датчик сработал! (coil активирован)\n", time.Now().Format("15:04:05"))
			}
		}
	}()

	// Ждем завершения или нажатия клавиши
	go func() {
		reader := bufio.NewReader(os.Stdin)
		reader.ReadString('\n')
		cancel()
	}()

	<-ctx.Done()
	fmt.Println("✓ Тест датчика завершен")
}

// testRejector тестирует работу отбраковщика
func testRejector(config *Config) {
	fmt.Println("\n=== ТЕСТ ОТБРАКОВЩИКА ===")
	fmt.Printf("Адрес ПЛК: %s\n", config.PLCAddress)
	fmt.Printf("Адрес отбраковщика (coil): %d\n", config.RejectorAddress)

	plc := devices.NewPLC(config.PLCAddress)

	// Подключение к ПЛК
	fmt.Print("Подключение к ПЛК... ")
	if err := plc.Connect(); err != nil {
		fmt.Printf("ОШИБКА: %v\n", err)
		return
	}
	fmt.Println("УСПЕШНО")
	defer plc.Disconnect()

	// Тест активации отбраковщика
	fmt.Print("Активация отбраковщика (импульс в coil)... ")
	if err := plc.ActivateRejector(config.RejectorAddress); err != nil {
		fmt.Printf("ОШИБКА: %v\n", err)
		return
	}
	fmt.Println("УСПЕШНО")
	fmt.Println("✅ Отбраковщик активирован (coil = 0xFF00)")

	// Ждем
	duration := time.Duration(config.RejectionDuration) * time.Millisecond
	fmt.Printf("Ожидание %v... ", duration)
	time.Sleep(duration)
	fmt.Println("ГОТОВО")

	// Тест деактивации отбраковщика
	fmt.Print("Деактивация отбраковщика (импульс в coil)... ")
	if err := plc.DeactivateRejector(config.RejectorAddress); err != nil {
		fmt.Printf("ОШИБКА: %v\n", err)
		return
	}
	fmt.Println("УСПЕШНО")
	fmt.Println("✅ Отбраковщик деактивирован (coil = 0x0000)")

	fmt.Println("✓ Тест отбраковщика завершен")
}

// testPrinter тестирует работу принтера
func testPrinter(config *Config) {
	fmt.Println("\n=== ТЕСТ ПРИНТЕРА ===")
	fmt.Printf("Адрес принтера: %s\n", config.PrinterAddress)

	printer := devices.NewNetworkPrinter(config.PrinterAddress)

	// Подключение к принтеру
	fmt.Print("Подключение к принтеру... ")
	if err := printer.Connect(); err != nil {
		fmt.Printf("ОШИБКА: %v\n", err)
		return
	}
	fmt.Println("УСПЕШНО")
	defer printer.Close()

	// Чтение шаблона этикетки
	fmt.Print("Чтение шаблона этикетки из templates/empty_label.tspl... ")
	templateData, err := os.ReadFile("templates/empty_label.tspl")
	if err != nil {
		fmt.Printf("ОШИБКА: %v\n", err)
		fmt.Println("Убедитесь, что файл templates/empty_label.tspl существует")
		return
	}
	fmt.Println("УСПЕШНО")

	template := string(templateData)
	fmt.Printf("Размер шаблона: %d байт\n", len(template))

	// Отправка команд на принтер
	fmt.Print("Отправка команд TSPL/2 на принтер... ")
	if err := printer.Print(template); err != nil {
		fmt.Printf("ОШИБКА: %v\n", err)
		return
	}
	fmt.Println("УСПЕШНО")

	fmt.Println("✅ Пустая тестовая этикетка отправлена на печать")
	fmt.Println("✓ Тест принтера завершен")
}

// testPrinterPallet тестирует работу принтера с шаблоном паллета
func testPrinterPallet(config *Config) {
	fmt.Println("\n=== ТЕСТ ПРИНТЕРА (ПАЛЛЕТ) ===")
	fmt.Printf("Адрес принтера: %s\n", config.PrinterAddress)

	printer := devices.NewNetworkPrinter(config.PrinterAddress)

	// Подключение к принтеру
	fmt.Print("Подключение к принтеру... ")
	if err := printer.Connect(); err != nil {
		fmt.Printf("ОШИБКА: %v\n", err)
		return
	}
	fmt.Println("УСПЕШНО")
	defer printer.Close()

	// Чтение шаблона этикетки паллета
	fmt.Print("Чтение шаблона этикетки из templates/pallet_label.tspl... ")
	templateData, err := os.ReadFile("templates/pallet_label.tspl")
	if err != nil {
		fmt.Printf("ОШИБКА: %v\n", err)
		fmt.Println("Убедитесь, что файл templates/pallet_label.tspl существует")
		return
	}
	fmt.Println("УСПЕШНО")

	template := string(templateData)
	fmt.Printf("Размер шаблона: %d байт\n", len(template))

	// Создание тестовых данных для этикетки паллета
	fmt.Print("Создание тестовых данных... ")
	palletData := models.NewTestPalletLabelData()
	fmt.Println("УСПЕШНО")
	fmt.Printf("Тестовые данные:\n")
	fmt.Printf("  Продукт: %s\n", palletData.ProductName)
	fmt.Printf("  Дата производства: %s\n", palletData.ProductionDate)
	fmt.Printf("  Номер партии: %s\n", palletData.BatchNumber)
	fmt.Printf("  Номер паллета: %s\n", palletData.PalletNumber)
	fmt.Printf("  GTIN: %s\n", palletData.GTIN)
	fmt.Printf("  Количество в паллете: %s\n", palletData.PalletQuantity)

	// Показываем сгенерированные данные для штрих-кода
	fmt.Printf("\nСгенерированные данные для штрих-кода:\n")
	fmt.Printf("  Дата для штрих-кода: %s\n", palletData.FormatDateForBarcode())
	fmt.Printf("  Данные штрих-кода: %s\n", palletData.GenerateBarcode())
	fmt.Printf("  Текст штрих-кода: %s\n", palletData.GenerateBarcodeText())

	// Заполнение шаблона данными
	fmt.Print("Заполнение шаблона тестовыми данными... ")
	filledTemplate := palletData.FillTemplate(template)
	fmt.Println("УСПЕШНО")
	fmt.Printf("Размер заполненного шаблона: %d байт\n", len(filledTemplate))

	// Вывод заполненного шаблона
	fmt.Println("\n=== ЗАПОЛНЕННЫЙ ШАБЛОН ===")
	fmt.Println(filledTemplate)
	fmt.Println("=== КОНЕЦ ШАБЛОНА ===\n")

	// Отправка команд на принтер
	fmt.Print("Отправка команд TSPL/2 на принтер... ")
	if err := printer.Print(filledTemplate); err != nil {
		fmt.Printf("ОШИБКА: %v\n", err)
		return
	}
	fmt.Println("УСПЕШНО")

	fmt.Println("✅ Этикетка паллета отправлена на печать")
	fmt.Println("✓ Тест принтера (паллет) завершен")
}

// complexTest выполняет комплексный тест всех устройств
func complexTest(config *Config) {
	fmt.Println("\n=== КОМПЛЕКСНЫЙ ТЕСТ ===")
	fmt.Println("Тестирование интеграции всех устройств...")

	// Подключение к устройствам
	camera := devices.NewCamera(config.CameraAddress, config.CameraScanCommand)
	plc := devices.NewPLC(config.PLCAddress)

	fmt.Print("Подключение к камере... ")
	if err := camera.Connect(); err != nil {
		fmt.Printf("ОШИБКА: %v\n", err)
		return
	}
	fmt.Println("УСПЕШНО")
	defer camera.Disconnect()

	fmt.Print("Подключение к ПЛК... ")
	if err := plc.Connect(); err != nil {
		fmt.Printf("ОШИБКА: %v\n", err)
		return
	}
	fmt.Println("УСПЕШНО")
	defer plc.Disconnect()

	fmt.Println("\nНачинаем комплексный тест:")
	fmt.Println("1. Мониторинг датчика (читаем coils)")
	fmt.Println("2. При срабатывании - сканирование камеры")
	fmt.Println("3. Если код не читается - активация отбраковщика (импульс в coil)")
	fmt.Printf("Адрес датчика (coil): %d\n", config.SensorAddress)
	fmt.Printf("Адрес отбраковщика (coil): %d\n", config.RejectorAddress)
	fmt.Println("Нажмите Enter для остановки...")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	events := make(chan bool, 10)
	if err := plc.MonitorSensor(ctx, config.SensorAddress, 50*time.Millisecond, events); err != nil {
		fmt.Printf("ОШИБКА запуска мониторинга: %v\n", err)
		return
	}

	// Горутина для остановки по нажатию Enter
	go func() {
		reader := bufio.NewReader(os.Stdin)
		reader.ReadString('\n')
		cancel()
	}()

	// Основной цикл обработки
	for {
		select {
		case <-ctx.Done():
			fmt.Println("✓ Комплексный тест завершен")
			return
		case <-events:
			fmt.Println("🔔 Датчик сработал! Сканирование...")

			// Сканирование камеры
			result, err := camera.Scan()
			if err != nil {
				fmt.Printf("❌ Ошибка сканирования: %v\n", err)
				continue
			}

			fmt.Printf("📷 Результат сканирования: '%s'\n", result)

			// Проверка результата
			if result == config.CameraAnswerNoread {
				fmt.Println("❌ Код не читается! Активация отбраковщика...")

				if err := plc.ActivateRejector(config.RejectorAddress); err != nil {
					fmt.Printf("❌ Ошибка активации отбраковщика: %v\n", err)
					continue
				}

				// Ждем заданное время
				time.Sleep(time.Duration(config.RejectionDuration) * time.Millisecond)

				if err := plc.DeactivateRejector(config.RejectorAddress); err != nil {
					fmt.Printf("❌ Ошибка деактивации отбраковщика: %v\n", err)
					continue
				}

				fmt.Println("✅ Отбраковка выполнена")
			} else {
				fmt.Println("✅ Код успешно прочитан")
			}
		}
	}
}

// showMenu показывает главное меню
func showMenu() {
	fmt.Println("\n" + strings.Repeat("=", 50))
	fmt.Println("           ТЕСТИРОВАНИЕ ОБОРУДОВАНИЯ")
	fmt.Println(strings.Repeat("=", 50))
	fmt.Println("1. Тест камеры")
	fmt.Println("2. Тест датчика")
	fmt.Println("3. Тест отбраковщика")
	fmt.Println("4. Тест принтера")
	fmt.Println("5. Тест принтера (паллет)")
	fmt.Println("6. Комплексный тест")
	fmt.Println("0. Выход")
	fmt.Println(strings.Repeat("=", 50))
	fmt.Print("Выберите опцию: ")
}

func main() {
	fmt.Println("Загрузка конфигурации...")
	config, err := loadConfig()
	if err != nil {
		log.Fatalf("Ошибка загрузки конфигурации: %v", err)
	}

	reader := bufio.NewReader(os.Stdin)

	for {
		showMenu()

		input, err := reader.ReadString('\n')
		if err != nil {
			fmt.Printf("Ошибка чтения ввода: %v\n", err)
			continue
		}

		choice := strings.TrimSpace(input)
		choiceNum, err := strconv.Atoi(choice)
		if err != nil {
			fmt.Println("Неверный ввод. Введите число от 0 до 6.")
			continue
		}

		switch choiceNum {
		case 1:
			testCamera(config)
		case 2:
			testSensor(config)
		case 3:
			testRejector(config)
		case 4:
			testPrinter(config)
		case 5:
			testPrinterPallet(config)
		case 6:
			complexTest(config)
		case 0:
			fmt.Println("До свидания!")
			return
		default:
			fmt.Println("Неверный выбор. Введите число от 0 до 6.")
		}

		fmt.Println("\nНажмите Enter для продолжения...")
		reader.ReadString('\n')
	}
}
