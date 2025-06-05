// internal/models/pallet_label.go
package models

import (
	"fmt"
	"strings"
	"time"
)

// PalletLabelData содержит данные для печати этикетки паллета
type PalletLabelData struct {
	ProductName    string // Название продукта
	ProductionDate string // Дата производства (например, "30.05.2025")
	BatchNumber    string // Номер партии
	PalletNumber   string // Номер паллета
	GTIN           string // GTIN код товара
	PalletQuantity string // Количество в паллете
}

// NewPalletLabelData создает новый экземпляр данных для этикетки паллета
func NewPalletLabelData(productName, productionDate, batchNumber, palletNumber, gtin, palletQuantity string) *PalletLabelData {
	return &PalletLabelData{
		ProductName:    productName,
		ProductionDate: productionDate,
		BatchNumber:    batchNumber,
		PalletNumber:   palletNumber,
		GTIN:           gtin,
		PalletQuantity: palletQuantity,
	}
}

// FormatDateForBarcode преобразует дату из формата "дд.мм.гггг" в "ггммдд"
func (p *PalletLabelData) FormatDateForBarcode() string {
	// Убираем кавычки из даты перед парсингом
	dateWithoutQuotes := strings.Trim(p.ProductionDate, "\"")

	// Парсим дату из формата "30.05.2025"
	parsedDate, err := time.Parse("02.01.2006", dateWithoutQuotes)
	if err != nil {
		// Если не удалось распарсить, возвращаем как есть (без кавычек)
		return dateWithoutQuotes
	}

	// Форматируем в "ггммдд" (250530)
	return parsedDate.Format("060102")
}

// GenerateBarcode генерирует строку для штрих-кода из данных
func (p *PalletLabelData) GenerateBarcode() string {
	// Убираем кавычки из данных для штрих-кода
	gtin := strings.Trim(p.GTIN, "\"")
	dateFormatted := p.FormatDateForBarcode()
	batch := strings.Trim(p.BatchNumber, "\"")
	pallet := strings.Trim(p.PalletNumber, "\"")

	// Форматируем номера с ведущими нулями
	batchFormatted := fmt.Sprintf("%05s", batch)   // 5 символов для партии
	palletFormatted := fmt.Sprintf("%05s", pallet) // 5 символов для паллета

	// Собираем штрих-код: (01)GTIN(11)ГГММДД(10)ПАРТИЯ(21)ПАЛЛЕТ
	barcode := fmt.Sprintf("01%s11%s10%s21%s",
		gtin, dateFormatted, batchFormatted, palletFormatted)

	return barcode
}

// GenerateBarcodeText генерирует читаемый текст штрих-кода
func (p *PalletLabelData) GenerateBarcodeText() string {
	gtin := strings.Trim(p.GTIN, "\"")
	dateFormatted := p.FormatDateForBarcode()
	batch := strings.Trim(p.BatchNumber, "\"")
	pallet := strings.Trim(p.PalletNumber, "\"")

	batchFormatted := fmt.Sprintf("%05s", batch)
	palletFormatted := fmt.Sprintf("%05s", pallet)

	// Собираем с скобками для читаемости
	return fmt.Sprintf("(01)%s(11)%s(10)%s(21)%s",
		gtin, dateFormatted, batchFormatted, palletFormatted)
}

// FillTemplate заполняет шаблон этикетки данными, заменяя плейсхолдеры на реальные значения
func (p *PalletLabelData) FillTemplate(template string) string {
	result := template

	// Заменяем плейсхолдеры на реальные значения
	result = strings.ReplaceAll(result, "%%PRODUCT_NAME%%", p.ProductName)
	result = strings.ReplaceAll(result, "%%PRODUCTION_DATE%%", p.ProductionDate)
	result = strings.ReplaceAll(result, "%%BATCH_NUMBER%%", p.BatchNumber)
	result = strings.ReplaceAll(result, "%%PALLET_NUMBER%%", p.PalletNumber)
	result = strings.ReplaceAll(result, "%%GTIN%%", p.GTIN)
	result = strings.ReplaceAll(result, "%%PALLET_QUANTITY%%", p.PalletQuantity)

	// Добавляем новые плейсхолдеры для штрих-кода
	result = strings.ReplaceAll(result, "%%BARCODE_DATA%%", p.GenerateBarcode())
	result = strings.ReplaceAll(result, "%%BARCODE_TEXT%%", p.GenerateBarcodeText())

	return result
}

// NewTestPalletLabelData создает тестовые данные для этикетки паллета
func NewTestPalletLabelData() *PalletLabelData {
	return &PalletLabelData{
		ProductName:    "Рожок Ванильный",
		ProductionDate: "02.06.2025",
		BatchNumber:    "562",
		PalletNumber:   "3",
		GTIN:           "14607054761241\"",
		PalletQuantity: "81",
	}
}
