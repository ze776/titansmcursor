package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time" // Раскомментирован и будет использоваться

	// "ezline/internal/config" // Понадобится для загрузки конфигурации
	"ezline/internal/devices" // Понадобится для работы с принтером
	"ezline/internal/models"  // Понадобится для данных этикетки
)

// Config структура для загрузки конфигурации (только адрес принтера)
type Config struct {
	PrinterAddress string `json:"printer_address"`
}

// loadConfig загружает конфигурацию из файла
func loadConfig() (*Config, error) {
	file, err := os.Open("config.json") // ИЗМЕНЕНО: Путь к config.json относительно корня проекта
	if err != nil {
		return nil, fmt.Errorf("ошибка открытия файла конфигурации config.json: %w", err)
	}
	defer file.Close()

	var config Config
	decoder := json.NewDecoder(file)
	if err := decoder.Decode(&config); err != nil {
		return nil, fmt.Errorf("ошибка декодирования конфигурации: %w", err)
	}

	return &config, nil
}

// Структура для хранения введенных пользователем данных
type UserInput struct {
	ProductName     string
	ProductionDate  string
	BatchNumber     string
	GTIN            string
	PalletQuantity  string
	NumberOfPallets int
	InvoiceNumber   string
}

// Функция для сбора данных от пользователя
func getInput(reader *bufio.Reader) (*UserInput, error) {
	fmt.Println("Введите данные для генерации этикеток:")

	fmt.Print("  Имя продукта: ")
	productName, _ := reader.ReadString('\n')

	fmt.Print("  Дата производства (дд.мм.гггг): ")
	productionDate, _ := reader.ReadString('\n')

	fmt.Print("  Номер партии: ")
	batchNumber, _ := reader.ReadString('\n')

	fmt.Print("  GTIN: ")
	gtin, _ := reader.ReadString('\n')

	fmt.Print("  Количество в паллете: ")
	palletQuantity, _ := reader.ReadString('\n')

	fmt.Print("  Количество паллет для печати: ")
	numPalletsStr, _ := reader.ReadString('\n')
	numPallets, err := strconv.Atoi(strings.TrimSpace(numPalletsStr))
	if err != nil {
		return nil, fmt.Errorf("некорректное количество паллет: %w", err)
	}

	fmt.Print("  Номер накладной: ")
	invoiceNumber, _ := reader.ReadString('\n')

	return &UserInput{
		ProductName:     strings.TrimSpace(productName),
		ProductionDate:  strings.TrimSpace(productionDate),
		BatchNumber:     strings.TrimSpace(batchNumber),
		GTIN:            strings.TrimSpace(gtin),
		PalletQuantity:  strings.TrimSpace(palletQuantity),
		NumberOfPallets: numPallets,
		InvoiceNumber:   strings.TrimSpace(invoiceNumber),
	}, nil
}

func main() {
	fmt.Println("Загрузка конфигурации...")
	cfg, err := loadConfig()
	if err != nil {
		fmt.Printf("Ошибка загрузки конфигурации: %v\n", err)
		return
	}
	fmt.Printf("Конфигурация загружена. Адрес принтера: %s\n", cfg.PrinterAddress)

	reader := bufio.NewReader(os.Stdin)

	userInput, err := getInput(reader)
	if err != nil {
		fmt.Printf("Ошибка ввода: %v\n", err)
		return
	}

	fmt.Println("\nВведенные данные:")
	fmt.Printf("  Имя продукта: %s\n", userInput.ProductName)
	fmt.Printf("  Дата производства: %s\n", userInput.ProductionDate)
	fmt.Printf("  Номер партии: %s\n", userInput.BatchNumber)
	fmt.Printf("  GTIN: %s\n", userInput.GTIN)
	fmt.Printf("  Количество в паллете: %s\n", userInput.PalletQuantity)
	fmt.Printf("  Количество паллет: %d\n", userInput.NumberOfPallets)
	fmt.Printf("  Номер накладной: %s\n", userInput.InvoiceNumber)

	if userInput.NumberOfPallets <= 0 {
		fmt.Println("\nКоличество паллет должно быть положительным числом.")
		return
	}
	if userInput.InvoiceNumber == "" {
		fmt.Println("\nНомер накладной не может быть пустым.")
		return
	}

	fmt.Println("\nГенерация данных для паллет и файла...")
	var allPalletData []*models.PalletLabelData

	// Создание имени файла
	formattedInvoiceIDForFileName := "WMS" + userInput.InvoiceNumber
	fileName := fmt.Sprintf("%s.xml", formattedInvoiceIDForFileName) // ИЗМЕНЕНО: Имя файла теперь WMS<Накладная>.xml

	file, err := os.Create(fileName)
	if err != nil {
		fmt.Printf("Ошибка создания файла %s: %v\n", fileName, err)
		return
	}
	defer file.Close()

	fmt.Printf("Данные паллет будут записаны в файл: %s\n", fileName)

	// Запись заголовка XML-подобной структуры
	_, err = file.WriteString("<?xml version=\"1.0\"?>\n<root>\n")
	if err != nil {
		fmt.Printf("Ошибка записи заголовка в файл: %v\n", err)
		return
	}

	formattedInvoiceID := "WMS" + userInput.InvoiceNumber

	for i := range userInput.NumberOfPallets {
		palletNumberStr := fmt.Sprintf("%d", i+1) // Номер паллеты

		palletData := models.NewPalletLabelData(
			userInput.ProductName,
			userInput.ProductionDate,
			userInput.BatchNumber,
			palletNumberStr,
			userInput.GTIN,
			userInput.PalletQuantity,
		)
		allPalletData = append(allPalletData, palletData)

		barcodeString := palletData.GenerateBarcode()

		// Формирование XML-подобного блока для текущей паллеты
		entry := fmt.Sprintf("\n<CodeNamesSerial>\n<cCodeNameSerial>%s</cCodeNameSerial>\n<cOutID>%s</cOutID>\n</CodeNamesSerial>\n",
			barcodeString, formattedInvoiceID)

		_, err = file.WriteString(entry)
		if err != nil {
			fmt.Printf("Ошибка записи данных для паллеты %s в файл: %v\n", palletNumberStr, err)
			// Можно добавить логику прерывания
		}
		fmt.Printf("  Данные для паллеты %s (штрих-код: %s) добавлены в файл.\n", palletNumberStr, barcodeString)
	}

	// Запись закрывающего тега XML-подобной структуры
	_, err = file.WriteString("\n</root>\n")
	if err != nil {
		fmt.Printf("Ошибка записи завершения файла: %v\n", err)
		// Не выходим, чтобы не прерывать печать, если она дальше
	}

	fmt.Printf("Всего сгенерировано данных для %d паллет.\n", len(allPalletData))
	fmt.Printf("Данные успешно записаны в файл %s в XML-подобном формате.\n", fileName)

	// Печать этикеток
	fmt.Println("\nНачинаем печать этикеток...")

	// Чтение шаблона этикетки
	templateFilePath := "templates/pallet_label.tspl" // ИЗМЕНЕНО: Путь к шаблону относительно корня проекта
	templateData, err := os.ReadFile(templateFilePath)
	if err != nil {
		fmt.Printf("Ошибка чтения файла шаблона %s: %v\n", templateFilePath, err)
		fmt.Println("Убедитесь, что файл шаблона существует и доступен.")
		return
	}
	templateString := string(templateData)
	fmt.Printf("Шаблон этикетки '%s' успешно загружен (размер: %d байт).\n", templateFilePath, len(templateString))

	printedCount := 0
	for idx, palletData := range allPalletData {
		fmt.Printf("\nПечать этикетки для паллеты %s (%d из %d)...\n", palletData.PalletNumber, idx+1, len(allPalletData))

		printer := devices.NewNetworkPrinter(cfg.PrinterAddress)

		fmt.Print("  Подключение к принтеру... ")
		if err := printer.Connect(); err != nil {
			fmt.Printf("ОШИБКА: %v\n", err)
			fmt.Print("Продолжить печать остальных этикеток? (да/нет): ")
			answer, _ := reader.ReadString('\n')
			if strings.TrimSpace(strings.ToLower(answer)) != "да" {
				fmt.Println("Печать остановлена пользователем.")
				return
			}
			continue // Переход к следующей этикетке
		}
		fmt.Println("УСПЕШНО")

		filledTemplate := palletData.FillTemplate(templateString)
		fmt.Printf("  Размер заполненного шаблона: %d байт\n", len(filledTemplate))
		// fmt.Println("ЗАПОЛНЕННЫЙ ШАБЛОН:") // Для отладки можно раскомментировать
		// fmt.Println(filledTemplate)

		fmt.Print("  Отправка на печать... ")
		if err := printer.Print(filledTemplate); err != nil {
			fmt.Printf("ОШИБКА: %v\n", err)
			printer.Close() // Закрываем соединение перед вопросом
			fmt.Print("Продолжить печать остальных этикеток? (да/нет): ")
			answer, _ := reader.ReadString('\n')
			if strings.TrimSpace(strings.ToLower(answer)) != "да" {
				fmt.Println("Печать остановлена пользователем.")
				return
			}
			continue // Переход к следующей этикетке
		}
		fmt.Println("УСПЕШНО")
		printedCount++

		printer.Close()
		fmt.Println("  Соединение с принтером закрыто.")

		// Небольшая пауза между печатью этикеток, чтобы принтер успел
		if idx < len(allPalletData)-1 {
			fmt.Println("  Пауза 1 секунда перед следующей этикеткой...")
			time.Sleep(10 * time.Second)
		}
	}

	fmt.Printf("\nПечать завершена. Всего напечатано этикеток: %d из %d.\n", printedCount, len(allPalletData))

	// TODO:
	// 5. Вывести сообщение об успешном завершении или ошибках.

	fmt.Println("\nУтилита для генерации и печати этикеток паллет завершила работу.")
}
