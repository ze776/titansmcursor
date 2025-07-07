package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"ezline/internal/config"
	"ezline/internal/devices"
	"ezline/internal/logger"
)

func main() {
	fmt.Println("=== ТЕСТ ПЕЧАТИ С ШАБЛОНАМИ TSC ===")

	// Загружаем конфигурацию
	cfg, err := config.LoadConfig("config.json")
	if err != nil {
		fmt.Printf("❌ Ошибка загрузки конфигурации: %v\n", err)
		return
	}

	// Создаем логгер
	log := logger.NewLogger()

	// Создаем принтер
	printer := devices.NewNetworkPrinter(cfg.PrinterAddress)

	// Подключаемся к принтеру
	fmt.Printf("🔌 Подключение к принтеру %s...\n", cfg.PrinterAddress)
	if err := printer.Connect(); err != nil {
		fmt.Printf("❌ Ошибка подключения к принтеру: %v\n", err)
		return
	}
	defer printer.Close()

	fmt.Println("✅ Принтер подключен")

	// Создаем менеджер шаблонов
	templateManager := NewTemplateManager(printer, log)

	// Тестируем загрузку шаблона
	fmt.Println("\n1. Тестируем загрузку шаблона...")
	if err := testLoadTemplate(templateManager); err != nil {
		fmt.Printf("❌ Ошибка загрузки шаблона: %v\n", err)
		return
	}

	// Тестируем вызов шаблона
	fmt.Println("\n2. Тестируем вызов шаблона...")
	if err := testRunTemplate(templateManager); err != nil {
		fmt.Printf("❌ Ошибка вызова шаблона: %v\n", err)
		return
	}

	fmt.Println("\n✅ Все тесты завершены успешно!")
}

// TemplateManager управляет шаблонами TSC
type TemplateManager struct {
	printer         *devices.NetworkPrinter
	loadedTemplates map[string]bool
	logger          logger.Logger
}

func NewTemplateManager(printer *devices.NetworkPrinter, log logger.Logger) *TemplateManager {
	return &TemplateManager{
		printer:         printer,
		loadedTemplates: make(map[string]bool),
		logger:          log,
	}
}

// LoadTemplate загружает шаблон в память принтера
func (tm *TemplateManager) LoadTemplate(templateName string, tsplCode string) error {
	fmt.Printf("📥 Загрузка шаблона '%s' в принтер...\n", templateName)

	// Формируем команду загрузки
	downloadCommand := fmt.Sprintf("DOWNLOAD \"%s.BAS\"\n%s\nEOP\n", templateName, tsplCode)

	// Отправляем команду на принтер
	if err := tm.printer.Print(downloadCommand); err != nil {
		return fmt.Errorf("ошибка загрузки шаблона: %v", err)
	}

	// Ждем немного для обработки
	time.Sleep(500 * time.Millisecond)

	// Отмечаем как загруженный
	tm.loadedTemplates[templateName] = true

	fmt.Printf("✅ Шаблон '%s' загружен в принтер\n", templateName)
	return nil
}

// RunTemplate запускает шаблон с параметрами
func (tm *TemplateManager) RunTemplate(templateName string, params ...string) error {
	fmt.Printf("🏃 Запуск шаблона '%s' с параметрами...\n", templateName)

	// Проверяем что шаблон загружен
	if !tm.loadedTemplates[templateName] {
		return fmt.Errorf("шаблон '%s' не загружен", templateName)
	}

	// Экранируем параметры для TSC
	escapedParams := make([]string, len(params))
	for i, param := range params {
		escapedParams[i] = fmt.Sprintf("\"%s\"", strings.ReplaceAll(param, "\"", "\\\""))
	}

	// Формируем команду вызова
	runCommand := fmt.Sprintf("RUN \"%s.BAS\"", templateName)
	if len(escapedParams) > 0 {
		runCommand += "," + strings.Join(escapedParams, ",")
	}
	runCommand += "\n"

	fmt.Printf("📤 Отправка команды: %s", runCommand)

	// Отправляем команду на принтер
	if err := tm.printer.Print(runCommand); err != nil {
		return fmt.Errorf("ошибка вызова шаблона: %v", err)
	}

	fmt.Printf("✅ Шаблон '%s' запущен на печать\n", templateName)
	return nil
}

// testLoadTemplate тестирует загрузку шаблона
func testLoadTemplate(tm *TemplateManager) error {
	// Читаем шаблон из файла
	templateData, err := os.ReadFile("templates/l01_template_tsc.bas")
	if err != nil {
		return fmt.Errorf("ошибка чтения файла шаблона: %v", err)
	}

	// Загружаем шаблон в принтер
	return tm.LoadTemplate("L01_TEMPLATE", string(templateData))
}

// testRunTemplate тестирует вызов шаблона с параметрами
func testRunTemplate(tm *TemplateManager) error {
	// Тестовые данные
	testParams := []string{
		"Мороженое Рожок Ванильный", // A$ - название продукта
		"02.01.2025",              // B$ - дата производства
		"01234567890123456789012", // C$ - данные штрих-кода
		"24",                      // D$ - количество в коробе
	}

	fmt.Println("📊 Тестовые параметры:")
	fmt.Printf("  A$ (продукт): %s\n", testParams[0])
	fmt.Printf("  B$ (дата): %s\n", testParams[1])
	fmt.Printf("  C$ (штрих-код): %s\n", testParams[2])
	fmt.Printf("  D$ (количество): %s\n", testParams[3])

	// Запускаем шаблон с параметрами
	return tm.RunTemplate("L01_TEMPLATE", testParams...)
}
