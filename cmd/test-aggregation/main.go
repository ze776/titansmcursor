package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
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
	PrinterAddress     string `json:"printer_address"`
}

// AggregationResult представляет результат агрегации
type AggregationResult struct {
	Codes     []string
	Timestamp time.Time
	BoxID     string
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

// performAggregationScan выполняет один снимок и разбирает все коды из ответа
func performAggregationScan(camera *devices.Camera, noReadValue string, maxScans int) *AggregationResult {
	fmt.Printf("\n=== СНИМОК КОРОБА (АГРЕГАЦИЯ) ===\n")
	fmt.Printf("Время: %s\n", time.Now().Format("15:04:05"))
	fmt.Printf("Послойная агрегация: камера снимает весь короб\n")

	uniqueCodes := make(map[string]bool)
	var scannedCodes []string

	fmt.Print("Выполнение снимка короба... ")

	code, err := camera.Scan()
	if err != nil {
		fmt.Printf("ОШИБКА: %v\n", err)
		return &AggregationResult{
			Codes:     scannedCodes,
			Timestamp: time.Now(),
			BoxID:     fmt.Sprintf("BOX_%s", time.Now().Format("20060102_150405")),
		}
	}

	// Очищаем код от служебных символов
	cleanCode := strings.ReplaceAll(code, "\x1d", "")

	if cleanCode == "" || cleanCode == noReadValue {
		fmt.Printf("NoRead\n")
		return &AggregationResult{
			Codes:     scannedCodes,
			Timestamp: time.Now(),
			BoxID:     fmt.Sprintf("BOX_%s", time.Now().Format("20060102_150405")),
		}
	}

	fmt.Printf("УСПЕШНО\n")
	fmt.Printf("Ответ камеры: %s\n", cleanCode)

	// Разбираем коды через пробелы
	codes := strings.Fields(cleanCode)
	fmt.Printf("Найдено кодов в снимке: %d\n", len(codes))

	for i, singleCode := range codes {
		singleCode = strings.TrimSpace(singleCode)
		if singleCode != "" && singleCode != noReadValue {
			// Проверяем уникальность каждого кода
			if !uniqueCodes[singleCode] {
				uniqueCodes[singleCode] = true
				scannedCodes = append(scannedCodes, singleCode)
				fmt.Printf("  %d. КОД: %s ✓\n", i+1, singleCode)
			} else {
				fmt.Printf("  %d. КОД: %s (дубликат, игнорируется)\n", i+1, singleCode)
			}
		} else if singleCode == noReadValue {
			fmt.Printf("  %d. NoRead (пропускается)\n", i+1)
		}
	}

	fmt.Printf("=== РЕЗУЛЬТАТ АГРЕГАЦИИ ===\n")
	fmt.Printf("Уникальных кодов в коробе: %d\n", len(scannedCodes))
	for i, code := range scannedCodes {
		fmt.Printf("  %d. %s\n", i+1, code)
	}

	return &AggregationResult{
		Codes:     scannedCodes,
		Timestamp: time.Now(),
		BoxID:     fmt.Sprintf("BOX_%s", time.Now().Format("20060102_150405")),
	}
}

// escapeTSPLQuotes экранирует кавычки для TSPL принтера
func escapeTSPLQuotes(text string) string {
	return strings.ReplaceAll(text, `"`, `\["]`)
}

// generateBoxLabel создает этикетку короба
func generateBoxLabel(result *AggregationResult) string {
	template := `SIZE 100 mm, 70 mm
GAP 3 mm, 0 mm
DIRECTION 1
REFERENCE 0,0
OFFSET 0 mm
SET PEEL OFF
SET CUTTER OFF
SET PARTIAL_CUTTER OFF
SET TEAR ON
CLS

TEXT 50,30,"3",0,1,1,"КОРОБКА АГРЕГАЦИИ"
TEXT 50,60,"2",0,1,1,"ID: %s"
TEXT 50,90,"2",0,1,1,"Время: %s"
TEXT 50,120,"2",0,1,1,"Количество кодов: %d"
TEXT 50,150,"1",0,1,1,"Коды:"
%s

PRINT 1,1
`

	// Генерируем список кодов для этикетки с экранированием кавычек
	var codeList strings.Builder
	for i, code := range result.Codes {
		y := 180 + (i * 25)
		escapedCode := escapeTSPLQuotes(code)
		codeList.WriteString(fmt.Sprintf(`TEXT 50,%d,"1",0,1,1,"%d. %s"`+"\n", y, i+1, escapedCode))
	}

	return fmt.Sprintf(template,
		escapeTSPLQuotes(result.BoxID),
		result.Timestamp.Format("02.01.2006 15:04:05"),
		len(result.Codes),
		codeList.String())
}

// printBoxLabel печатает этикетку короба
func printBoxLabel(printer *devices.NetworkPrinter, result *AggregationResult) error {
	fmt.Printf("\n=== ПЕЧАТЬ ЭТИКЕТКИ КОРОБА ===\n")
	fmt.Printf("ID короба: %s\n", result.BoxID)

	label := generateBoxLabel(result)

	fmt.Println("Содержимое этикетки:")
	fmt.Println("---")
	fmt.Println(label)
	fmt.Println("---")

	fmt.Print("Отправка на принтер... ")
	if err := printer.Print(label); err != nil {
		fmt.Printf("ОШИБКА: %v\n", err)
		return err
	}

	fmt.Println("УСПЕШНО")
	fmt.Printf("✅ Этикетка короба '%s' отправлена на печать\n", result.BoxID)

	return nil
}

// testAggregationMode тестирует режим агрегации
func testAggregationMode(config *Config) {
	fmt.Println("\n=== ТЕСТ РЕЖИМА АГРЕГАЦИИ ===")
	fmt.Printf("Адрес камеры: %s\n", config.CameraAddress)
	fmt.Printf("Адрес принтера: %s\n", config.PrinterAddress)

	// Настройка камеры
	camera := devices.NewCamera(config.CameraAddress, config.CameraScanCommand)

	fmt.Print("Подключение к камере... ")
	if err := camera.Connect(); err != nil {
		fmt.Printf("ОШИБКА: %v\n", err)
		return
	}
	fmt.Println("УСПЕШНО")
	defer camera.Disconnect()

	// Настройка принтера
	printer := devices.NewNetworkPrinter(config.PrinterAddress)

	fmt.Print("Подключение к принтеру... ")
	if err := printer.Connect(); err != nil {
		fmt.Printf("ОШИБКА: %v\n", err)
		return
	}
	fmt.Println("УСПЕШНО")
	defer printer.Close()

	reader := bufio.NewReader(os.Stdin)

	for {
		fmt.Println("\n" + strings.Repeat("=", 50))
		fmt.Println("Нажмите Enter для снимка короба или 'q' для выхода:")

		input, _ := reader.ReadString('\n')
		input = strings.TrimSpace(input)

		if input == "q" || input == "Q" {
			break
		}

		// Выполняем агрегацию (один снимок короба)
		result := performAggregationScan(camera, config.CameraAnswerNoread, 1)

		if len(result.Codes) == 0 {
			fmt.Println("❌ Коды не найдены, этикетка не будет печататься")
			continue
		}

		// Печатаем этикетку
		if err := printBoxLabel(printer, result); err != nil {
			fmt.Printf("❌ Ошибка печати этикетки: %v\n", err)
		}
	}

	fmt.Println("✓ Тест агрегации завершен")
}

// testSingleAggregationCycle выполняет один снимок агрегации без печати
func testSingleAggregationCycle(config *Config) {
	fmt.Println("\n=== ОДНОКРАТНЫЙ СНИМОК КОРОБА ===")

	camera := devices.NewCamera(config.CameraAddress, config.CameraScanCommand)

	fmt.Print("Подключение к камере... ")
	if err := camera.Connect(); err != nil {
		fmt.Printf("ОШИБКА: %v\n", err)
		return
	}
	fmt.Println("УСПЕШНО")
	defer camera.Disconnect()

	// Выполняем один снимок короба
	result := performAggregationScan(camera, config.CameraAnswerNoread, 1)

	if len(result.Codes) > 0 {
		fmt.Printf("\n✅ Найдено %d уникальных кодов в коробе\n", len(result.Codes))
		fmt.Printf("ID короба: %s\n", result.BoxID)

		// Показываем как будет выглядеть этикетка
		label := generateBoxLabel(result)
		fmt.Println("\nСодержимое этикетки короба:")
		fmt.Println(strings.Repeat("-", 40))
		fmt.Println(label)
		fmt.Println(strings.Repeat("-", 40))
	} else {
		fmt.Println("❌ Коды не найдены")
	}
}

// showMenu показывает меню
func showMenu() {
	fmt.Println("\n" + strings.Repeat("=", 50))
	fmt.Println("ТЕСТИРОВАНИЕ РЕЖИМА АГРЕГАЦИИ")
	fmt.Println(strings.Repeat("=", 50))
	fmt.Println("1. Интерактивный тест (с печатью этикеток)")
	fmt.Println("2. Однократный тест (без печати)")
	fmt.Println("3. Тест печати этикетки L01")
	fmt.Println("4. Тест шаблона этикетки L01 (без принтера)")
	fmt.Println("5. Тест печати этикетки L02")
	fmt.Println("6. Тест шаблона L01 template (l01_template.tspl)")
	fmt.Println("7. Выход")
	fmt.Print("Выберите опцию (1-7): ")
}

// testL01LabelPrint тестирует печать этикетки L01 агрегации
func testL01LabelPrint(config *Config) {
	fmt.Println("\n=== ТЕСТ ПЕЧАТИ ЭТИКЕТКИ L01 ===")
	fmt.Printf("Адрес принтера: %s\n", config.PrinterAddress)

	// Создание тестовых данных с вашими реальными данными
	labelData := models.NewAggregationBoxLabelData(
		`0104680156410272215!CaYDykLO_(j93Y186`, // код короба
		`Вода минеральная лечебно-столовая питьевая "Ветлуга" газированная 0,5 л ПЭТ.`, // название продукта
		"11.06.2025",     // дата производства
		"04600000000000", // gtin_group
		5,                // количество L00
	)

	fmt.Printf("Данные для этикетки:\n")
	fmt.Printf("  Код: %s\n", labelData.Code)
	fmt.Printf("  Продукт: %s\n", labelData.ProductName)
	fmt.Printf("  Дата: %s\n", labelData.ProductionDate)
	fmt.Printf("  Штрих-код: %s\n", labelData.GenerateBarcode())

	// Настройка принтера
	printer := devices.NewNetworkPrinter(config.PrinterAddress)

	fmt.Print("Подключение к принтеру... ")
	if err := printer.Connect(); err != nil {
		fmt.Printf("ОШИБКА: %v\n", err)
		return
	}
	fmt.Println("УСПЕШНО")
	defer printer.Close()

	// Чтение шаблона этикетки
	fmt.Print("Чтение шаблона из templates/aggregation_box_label.tspl... ")
	templateData, err := os.ReadFile("templates/l01_template.tspl")
	if err != nil {
		fmt.Printf("ОШИБКА: %v\n", err)
		fmt.Println("Убедитесь, что файл templates/aggregation_box_label.tspl существует")
		return
	}
	fmt.Println("УСПЕШНО")

	template := string(templateData)
	fmt.Printf("Размер шаблона: %d байт\n", len(template))

	// Заполнение шаблона данными
	fmt.Print("Заполнение шаблона данными... ")
	filledTemplate := labelData.FillTemplate(template)
	fmt.Println("УСПЕШНО")
	fmt.Printf("Размер заполненного шаблона: %d байт\n", len(filledTemplate))

	// Вывод заполненного шаблона
	fmt.Println("\n=== ЗАПОЛНЕННЫЙ ШАБЛОН ЭТИКЕТКИ L01 ===")
	fmt.Println(filledTemplate)
	fmt.Println("=== КОНЕЦ ШАБЛОНА ===\n")

	// Отправка команд на принтер
	fmt.Print("Отправка этикетки на принтер... ")
	if err := printer.Print(filledTemplate); err != nil {
		fmt.Printf("ОШИБКА: %v\n", err)
		return
	}
	fmt.Println("УСПЕШНО")

	fmt.Println("✅ Этикетка L01 агрегации отправлена на печать")
	fmt.Println("✓ Тест печати этикетки L01 завершен")
}

// testL01LabelTemplate тестирует заполнение шаблона L01 без подключения к принтеру
func testL01LabelTemplate() {
	fmt.Println("\n=== ТЕСТ ШАБЛОНА ЭТИКЕТКИ L01 (БЕЗ ПРИНТЕРА) ===")

	// Создание тестовых данных с вашими реальными данными
	labelData := models.NewAggregationBoxLabelData(
		`0104680156410289215"g?QL:az8Gi5`,       // код короба
		`Вода "Ветлуга" газированная 0,5 л ПЭТ`, // название продукта
		`11.06.2025`,     // дата производства
		"04600000000000", // gtin_group
		5,                // количество L00
	)

	fmt.Printf("Исходные данные:\n")
	fmt.Printf("  Код: %s\n", labelData.Code)
	fmt.Printf("  Продукт: %s\n", labelData.ProductName)
	fmt.Printf("  Дата: %s\n", labelData.ProductionDate)

	fmt.Printf("\nДанные для штрих-кода:\n")
	fmt.Printf("  Barcode Data: %s\n", labelData.GenerateBarcode())
	fmt.Printf("  Barcode Text: %s\n", labelData.GenerateBarcodeText())

	// Чтение шаблона этикетки
	fmt.Print("\nЧтение шаблона из templates/aggregation_box_label.tspl... ")
	templateData, err := os.ReadFile("templates/aggregation_box_label.tspl")
	if err != nil {
		fmt.Printf("ОШИБКА: %v\n", err)
		fmt.Println("Убедитесь, что файл templates/aggregation_box_label.tspl существует")
		return
	}
	fmt.Println("УСПЕШНО")

	template := string(templateData)

	// Заполнение шаблона данными
	fmt.Print("Заполнение шаблона данными... ")
	filledTemplate := labelData.FillTemplate(template)
	fmt.Println("УСПЕШНО")

	// Вывод заполненного шаблона
	fmt.Println("\n=== ЗАПОЛНЕННЫЙ ШАБЛОН ЭТИКЕТКИ L01 ===")
	fmt.Println(filledTemplate)
	fmt.Println("=== КОНЕЦ ШАБЛОНА ===\n")

	// Анализ кавычек
	fmt.Println("=== АНАЛИЗ КАВЫЧЕК ===")
	fmt.Printf("Количество кавычек (\") в коде: %d\n", strings.Count(labelData.Code, `"`))
	fmt.Printf("Количество кавычек (\") в barcode data: %d\n", strings.Count(labelData.GenerateBarcode(), `"`))
	fmt.Printf("Количество кавычек (\") в заполненном шаблоне: %d\n", strings.Count(filledTemplate, `"`))

	if strings.Contains(filledTemplate, `"`) {
		fmt.Println("⚠️  ВНИМАНИЕ: В шаблоне есть кавычки - это может вызвать проблемы в TSPL!")
	} else {
		fmt.Println("✅ Кавычки отсутствуют в шаблоне")
	}

	fmt.Println("✓ Тест шаблона завершен")
}

// testL02LabelPrint тестирует печать этикетки L02 агрегации (паллета)
func testL02LabelPrint(config *Config) {
	fmt.Println("\n=== ТЕСТ ПЕЧАТИ ЭТИКЕТКИ L02 (ПАЛЛЕТА) ===")
	fmt.Printf("Адрес принтера: %s\n", config.PrinterAddress)

	// Создание тестовых данных для паллеты
	labelData := models.NewAggregationPalletLabelData(
		`00146801564100201973`, // код паллеты (другой код)
		`Вода минеральная лечебно-столовая питьевая "Ветлуга" газированная 0,5 л ПЭТ.`, // название продукта
		"16.06.2025", // дата производства
		80,           // количество коробок
	)

	fmt.Printf("Данные для этикетки паллеты:\n")
	fmt.Printf("  Код: %s\n", labelData.Code)
	fmt.Printf("  Продукт: %s\n", labelData.ProductName)
	fmt.Printf("  Дата: %s\n", labelData.ProductionDate)
	fmt.Printf("  Коробок: %d\n", labelData.BoxCount)
	fmt.Printf("  Штрих-код: %s\n", labelData.GenerateBarcode())

	// Настройка принтера
	printer := devices.NewNetworkPrinter(config.PrinterAddress)

	fmt.Print("Подключение к принтеру... ")
	if err := printer.Connect(); err != nil {
		fmt.Printf("ОШИБКА: %v\n", err)
		return
	}
	fmt.Println("УСПЕШНО")
	defer printer.Close()

	// Чтение шаблона этикетки паллеты
	fmt.Print("Чтение шаблона из templates/aggregation_pallet_label.tspl... ")
	templateData, err := os.ReadFile("templates/aggregation_pallet_label.tspl")
	if err != nil {
		fmt.Printf("ОШИБКА: %v\n", err)
		fmt.Println("Убедитесь, что файл templates/aggregation_pallet_label.tspl существует")
		return
	}
	fmt.Println("УСПЕШНО")

	template := string(templateData)
	fmt.Printf("Размер шаблона: %d байт\n", len(template))

	// Заполнение шаблона данными
	fmt.Print("Заполнение шаблона данными... ")
	filledTemplate := labelData.FillTemplate(template)
	fmt.Println("УСПЕШНО")
	fmt.Printf("Размер заполненного шаблона: %d байт\n", len(filledTemplate))

	// Вывод заполненного шаблона
	fmt.Println("\n=== ЗАПОЛНЕННЫЙ ШАБЛОН ЭТИКЕТКИ L02 ===")
	fmt.Println(filledTemplate)
	fmt.Println("=== КОНЕЦ ШАБЛОНА ===\n")

	// Отправка команд на принтер
	fmt.Print("Отправка этикетки на принтер... ")
	if err := printer.Print(filledTemplate); err != nil {
		fmt.Printf("ОШИБКА: %v\n", err)
		return
	}
	fmt.Println("УСПЕШНО")

	fmt.Println("✅ Этикетка L02 паллеты отправлена на печать")
	fmt.Println("✓ Тест печати этикетки L02 завершен")
}

// testL01TemplateFile тестирует шаблон l01_template.tspl
func testL01TemplateFile() {
	fmt.Println("\n=== ТЕСТ ШАБЛОНА L01_TEMPLATE.TSPL ===")

	// Создание тестовых данных с вашим кодом (без GS1 символов - они добавятся автоматически)
	labelData := models.NewAggregationBoxLabelData(
		`0104680156410272215!CaYDykLO_(j93Y186`, // ваш тестовый код как код короба
		`Тестовый продукт для L01 Template`,     // название продукта
		`19.06.2025`,     // дата производства
		"04600000000000", // gtin_group
		5,                // количество L00
	)

	fmt.Printf("Исходные данные:\n")
	fmt.Printf("  Код: %s\n", labelData.Code)
	fmt.Printf("  Продукт: %s\n", labelData.ProductName)
	fmt.Printf("  Дата: %s\n", labelData.ProductionDate)

	fmt.Printf("\nДанные для штрих-кода:\n")
	fmt.Printf("  Исходный код: %s\n", labelData.GenerateBarcode())
	fmt.Printf("  GS1 Group формат: %s\n", labelData.ConvertToGS1GroupFormat())
	fmt.Printf("  Barcode Text: %s\n", labelData.GenerateBarcodeText())

	// Чтение шаблона этикетки
	fmt.Print("\nЧтение шаблона из templates/l01_template.tspl... ")
	templateData, err := os.ReadFile("templates/l01_template.tspl")
	if err != nil {
		fmt.Printf("ОШИБКА: %v\n", err)
		fmt.Println("Убедитесь, что файл templates/l01_template.tspl существует")
		return
	}
	fmt.Println("УСПЕШНО")

	template := string(templateData)
	fmt.Printf("Размер шаблона: %d байт\n", len(template))

	// Показываем содержимое оригинального шаблона
	fmt.Println("\n=== ОРИГИНАЛЬНЫЙ ШАБЛОН L01_TEMPLATE.TSPL ===")
	fmt.Println(template)
	fmt.Println("=== КОНЕЦ ОРИГИНАЛЬНОГО ШАБЛОНА ===")

	// Заполнение шаблона данными
	fmt.Print("\nЗаполнение шаблона данными... ")
	filledTemplate := labelData.FillTemplate(template)
	fmt.Println("УСПЕШНО")
	fmt.Printf("Размер заполненного шаблона: %d байт\n", len(filledTemplate))

	// Вывод заполненного шаблона
	fmt.Println("\n=== ЗАПОЛНЕННЫЙ ШАБЛОН L01_TEMPLATE.TSPL ===")
	fmt.Println(filledTemplate)
	fmt.Println("=== КОНЕЦ ЗАПОЛНЕННОГО ШАБЛОНА ===\n")

	// Анализ автоматического GS1 преобразования
	fmt.Println("=== АНАЛИЗ АВТОМАТИЧЕСКОГО GS1 ПРЕОБРАЗОВАНИЯ ===")
	gs1Code := labelData.ConvertToGS1GroupFormat()
	fmt.Printf("Исходный код: %s\n", labelData.Code)
	fmt.Printf("GS1 код: %s\n", gs1Code)
	fmt.Printf("Содержит FNC1 (~1): %t\n", strings.Contains(gs1Code, "~1"))
	fmt.Printf("Содержит GS (~]): %t\n", strings.Contains(gs1Code, "~]"))
	fmt.Printf("Шаблон содержит DMATRIX: %t\n", strings.Contains(template, "DMATRIX"))
	fmt.Printf("Будет использован GS1 формат: %t\n", strings.Contains(template, "DMATRIX"))

	// Анализ кавычек и специальных символов
	fmt.Println("\n=== АНАЛИЗ КОДА И ШАБЛОНА ===")
	fmt.Printf("Количество кавычек (\") в коде: %d\n", strings.Count(labelData.Code, `"`))
	fmt.Printf("Количество восклицательных знаков (!) в коде: %d\n", strings.Count(labelData.Code, `!`))
	fmt.Printf("Количество кавычек (\") в barcode data: %d\n", strings.Count(labelData.GenerateBarcode(), `"`))
	fmt.Printf("Количество кавычек (\") в заполненном шаблоне: %d\n", strings.Count(filledTemplate, `"`))

	if strings.Contains(filledTemplate, `"`) {
		fmt.Println("⚠️  ВНИМАНИЕ: В заполненном шаблоне есть кавычки - это может вызвать проблемы в TSPL!")
	} else {
		fmt.Println("✅ Кавычки отсутствуют в заполненном шаблоне")
	}

	// Анализ специальных символов в коде
	fmt.Printf("\nСпециальные символы в коде: ")
	hasSpecial := false
	for _, char := range "\"!@#$%^&*(){}[]|\\:;'<>?/~`_" {
		if strings.ContainsRune(labelData.Code, char) {
			fmt.Printf("%c ", char)
			hasSpecial = true
		}
	}
	if !hasSpecial {
		fmt.Print("только буквы и цифры")
	}
	fmt.Println()

	fmt.Println("\n✅ Этикетка L01_TEMPLATE готова к использованию")
	fmt.Println("✓ Тест шаблона L01_TEMPLATE завершен")
}

func main() {
	fmt.Println("Загрузка конфигурации...")
	config, err := loadConfig()
	if err != nil {
		fmt.Printf("Ошибка загрузки конфигурации: %v\n", err)
		return
	}

	reader := bufio.NewReader(os.Stdin)

	for {
		showMenu()

		choice, _ := reader.ReadString('\n')
		choice = strings.TrimSpace(choice)

		switch choice {
		case "1":
			testAggregationMode(config)
		case "2":
			testSingleAggregationCycle(config)
		case "3":
			testL01LabelPrint(config)
		case "4":
			testL01LabelTemplate()
		case "5":
			testL02LabelPrint(config)
		case "6":
			testL01TemplateFile()
		case "7":
			fmt.Println("До свидания!")
			return
		default:
			fmt.Println("Неверный выбор. Попробуйте снова.")
		}
	}
}
