// internal/models/aggregation_label.go
package models

import (
	"fmt"
	"strings"
)

// AggregationBoxLabelData содержит данные для печати этикетки коробки L01
type AggregationBoxLabelData struct {
	Code           string // Код агрегации L01
	ProductName    string // Название продукта
	GTINGroup      string // GTIN групповой упаковки
	ProductionDate string // Дата производства (например, "30.05.2025")
	L00Count       int    // Количество L00 кодов в коробке
}

// NewAggregationBoxLabelData создает новый экземпляр данных для этикетки коробки L01
func NewAggregationBoxLabelData(code, productName, productionDate, gtinGroup string, l00Count int) *AggregationBoxLabelData {
	return &AggregationBoxLabelData{
		Code:           code,
		ProductName:    productName,
		GTINGroup:      gtinGroup,
		ProductionDate: productionDate,
		L00Count:       l00Count,
	}
}

// GenerateBarcode генерирует строку для штрих-кода (используем сам код агрегации)
func (a *AggregationBoxLabelData) GenerateBarcode() string {
	// Для агрегации просто возвращаем код как есть (без кавычек в начале/конце)
	return strings.Trim(a.Code, "\"")
}

// GenerateBarcodeText генерирует читаемый текст штрих-кода с скобками для идентификаторов
func (a *AggregationBoxLabelData) GenerateBarcodeText() string {
	code := strings.Trim(a.Code, "\"")

	// Проверяем, что код начинается с 01 (GTIN)
	if len(code) > 16 && strings.HasPrefix(code, "01") {
		// Разбираем GS1 код:
		// 01 + 14 цифр GTIN + 21 + серийный номер
		gtin := code[2:16]     // GTIN: 14 цифр после "01"
		remaining := code[16:] // Остаток после GTIN

		// Проверяем, что после GTIN идет "21" (серийный номер)
		if strings.HasPrefix(remaining, "21") {
			serialNumber := remaining[2:] // Серийный номер после "21"
			return fmt.Sprintf("(01)%s(21)%s", gtin, serialNumber)
		}
	}

	// Если не удалось разобрать, возвращаем как есть
	return code
}

// ConvertToGS1GroupFormat преобразует код в GS1 формат для группового шаблона (l01_template)
func (a *AggregationBoxLabelData) ConvertToGS1GroupFormat() string {
	code := strings.Trim(a.Code, "\"")

	// Если код уже содержит GS1 символы, возвращаем как есть
	if strings.HasPrefix(code, "~1") {
		return code
	}

	// Если код короче 6 символов, просто добавляем FNC1
	if len(code) < 6 {
		return "~1" + code
	}

	// Разделяем код: основная часть и последние 6 символов
	mainPart := code[:len(code)-6] // Основная часть (без последних 6)
	lastSix := code[len(code)-6:]  // Последние 6 символов

	// Создаем GS1 код: ~1 + основная часть + ~] + последние 6 символов
	gs1Code := "~1" + mainPart + "~]" + lastSix

	return gs1Code
}

// FillTemplate заполняет шаблон этикетки данными, заменяя плейсхолдеры на реальные значения
func (a *AggregationBoxLabelData) FillTemplate(template string) string {
	result := template

	// Получаем данные
	productName := a.ProductName
	productionDate := a.ProductionDate
	gtinGroup := a.GTINGroup
	barcodeData := a.GenerateBarcode()
	barcodeText := a.GenerateBarcodeText()
	l00Count := fmt.Sprintf("%d", a.L00Count)

	// Проверяем, используется ли групповой шаблон (l01_template) с DataMatrix
	// Если да, то преобразуем код в GS1 формат с FNC1 и GS символами
	if strings.Contains(template, "DMATRIX") && (strings.Contains(template, "TEST.BAS") || strings.Contains(template, "l01_template")) {
		barcodeData = a.ConvertToGS1GroupFormat()
	}

	// Экранируем кавычки для TSPL: " становится \["]
	productName = strings.ReplaceAll(productName, `"`, `\["]`)
	productionDate = strings.ReplaceAll(productionDate, `"`, `\["]`)
	gtinGroup = strings.ReplaceAll(gtinGroup, `"`, `\["]`)
	barcodeData = strings.ReplaceAll(barcodeData, `"`, `\["]`)
	barcodeText = strings.ReplaceAll(barcodeText, `"`, `\["]`)

	// Заменяем плейсхолдеры на экранированные значения
	result = strings.ReplaceAll(result, "%%PRODUCT_NAME%%", productName)
	result = strings.ReplaceAll(result, "%%PRODUCTION_DATE%%", productionDate)
	result = strings.ReplaceAll(result, "%%GTIN_GROUP%%", gtinGroup)
	result = strings.ReplaceAll(result, "%%BARCODE_DATA%%", barcodeData)
	result = strings.ReplaceAll(result, "%%BARCODE_TEXT%%", barcodeText)
	result = strings.ReplaceAll(result, "%%L00_COUNT%%", l00Count)

	return result
}

// AggregationPalletLabelData содержит данные для печати этикетки паллеты L02
type AggregationPalletLabelData struct {
	Code           string // Код агрегации L02
	ProductName    string // Название продукта
	ProductionDate string // Дата производства (например, "30.05.2025")
	BoxCount       int    // Количество коробок в паллете
}

// NewAggregationPalletLabelData создает новый экземпляр данных для этикетки паллеты L02
func NewAggregationPalletLabelData(code, productName, productionDate string, boxCount int) *AggregationPalletLabelData {
	return &AggregationPalletLabelData{
		Code:           code,
		ProductName:    productName,
		ProductionDate: productionDate,
		BoxCount:       boxCount,
	}
}

// GenerateBarcode генерирует строку для штрих-кода (используем сам код агрегации)
func (a *AggregationPalletLabelData) GenerateBarcode() string {
	// Для агрегации просто возвращаем код как есть (без кавычек в начале/конце)
	return strings.Trim(a.Code, "\"")
}

// GenerateBarcodeText генерирует читаемый текст штрих-кода с скобками для идентификаторов
func (a *AggregationPalletLabelData) GenerateBarcodeText() string {
	code := strings.Trim(a.Code, "\"")

	// Проверяем, что код начинается с 01 (GTIN)
	if len(code) > 16 && strings.HasPrefix(code, "01") {
		// Разбираем GS1 код:
		// 01 + 14 цифр GTIN + 21 + серийный номер
		gtin := code[2:16]     // GTIN: 14 цифр после "01"
		remaining := code[16:] // Остаток после GTIN

		// Проверяем, что после GTIN идет "21" (серийный номер)
		if strings.HasPrefix(remaining, "21") {
			serialNumber := remaining[2:] // Серийный номер после "21"
			return fmt.Sprintf("(01)%s(21)%s", gtin, serialNumber)
		}
	}

	// Если не удалось разобрать, возвращаем как есть
	return code
}

// FillTemplate заполняет шаблон этикетки паллеты данными, заменяя плейсхолдеры на реальные значения
func (a *AggregationPalletLabelData) FillTemplate(template string) string {
	result := template

	// Получаем данные
	productName := a.ProductName
	productionDate := a.ProductionDate
	barcodeData := a.GenerateBarcode()
	barcodeText := a.GenerateBarcodeText()
	boxCount := fmt.Sprintf("%d", a.BoxCount)

	// Экранируем кавычки для TSPL: " становится \["]
	productName = strings.ReplaceAll(productName, `"`, `\["]`)
	productionDate = strings.ReplaceAll(productionDate, `"`, `\["]`)
	barcodeData = strings.ReplaceAll(barcodeData, `"`, `\["]`)
	barcodeText = strings.ReplaceAll(barcodeText, `"`, `\["]`)

	// Заменяем плейсхолдеры на экранированные значения
	result = strings.ReplaceAll(result, "%%PRODUCT_NAME%%", productName)
	result = strings.ReplaceAll(result, "%%PRODUCTION_DATE%%", productionDate)
	result = strings.ReplaceAll(result, "%%BOX_COUNT%%", boxCount)
	result = strings.ReplaceAll(result, "%%BARCODE_DATA%%", barcodeData)
	result = strings.ReplaceAll(result, "%%BARCODE_TEXT%%", barcodeText)

	return result
}

// NewTestL01LabelData создает тестовые данные для этикетки коробки (L01)
func NewTestL01LabelData() *AggregationBoxLabelData {
	return &AggregationBoxLabelData{
		Code:           "01234567890123456789012",
		ProductName:    "Рожок Ванильный",
		GTINGroup:      "04600000000000",
		ProductionDate: "02.06.2025",
		L00Count:       5,
	}
}

// NewTestL02LabelData создает тестовые данные для этикетки паллеты (L02)
func NewTestL02LabelData() *AggregationPalletLabelData {
	return &AggregationPalletLabelData{
		Code:           "02345678901234567890123",
		ProductName:    "Рожок Ванильный",
		ProductionDate: "02.06.2025",
		BoxCount:       10,
	}
}
