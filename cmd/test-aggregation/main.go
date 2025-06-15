package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"ezline/internal/devices"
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
	fmt.Println("3. Выход")
	fmt.Print("Выберите опцию (1-3): ")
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
			fmt.Println("До свидания!")
			return
		default:
			fmt.Println("Неверный выбор. Попробуйте снова.")
		}
	}
}
