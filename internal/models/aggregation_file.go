// internal/models/aggregation_file.go
package models

import (
	"encoding/xml"
	"time"
)

// AggregationFile представляет структуру входного файла IN_AGGREGATION_*.xml
type AggregationFile struct {
	XMLName xml.Name `xml:"root"`

	// Базовая информация (аналогично OUT_MARK)
	Division         string `xml:"division"`
	DestinationN     string `xml:"destination_N"`
	ManufacturerName string `xml:"manufacturer_name"`
	ManufacturerINN  string `xml:"manufacturer_inn"`
	Data             string `xml:"data"`
	Batch            string `xml:"batch"`
	DocumentID       string `xml:"document_id"`
	GTINName         string `xml:"gtin_N"`
	GTIN             string `xml:"gtin"`
	GTINGroup        string `xml:"gtin_group"`
	LineID           string `xml:"line_id"`

	// Количественная информация (всегда все поля)
	CodeDivision struct {
		L00All   int `xml:"l_00_all"`    // Индивидуальные коды
		L01All   int `xml:"l_01_all"`    // Групповые упаковки
		L02All   int `xml:"l_02_all"`    // Транспортные упаковки
		L00Per01 int `xml:"l_00_per_01"` // Товаров в группу
		L01Per02 int `xml:"l_01_per_02"` // Групп в транспорт
	} `xml:"code_division"`

	// Настройки агрегации
	AggregationSettings struct {
		Level       string `xml:"aggregation_level"` // full | box_only
		L01Template string `xml:"l01_template"`      // group | transport
		Mode        string `xml:"aggregation_mode"`  // predefined | scan_on_fly
	} `xml:"aggregation_settings"`

	// Коды для агрегации
	CodesL00 struct {
		Codes []string `xml:"code"`
	} `xml:"codes_l00"`

	CodesL01 struct {
		Codes []string `xml:"code"`
	} `xml:"codes_l01"`

	CodesL02 struct {
		Codes []string `xml:"code"`
	} `xml:"codes_l02"`
}

// Константы для уровней агрегации
const (
	AggregationLevelFull    = "full"
	AggregationLevelBoxOnly = "box_only"
)

// Константы для типов шаблонов L01
const (
	L01TemplateGroup     = "group"
	L01TemplateTransport = "transport"
)

// Константы для режимов агрегации
const (
	AggregationModePredefined = "predefined"
	AggregationModeScanOnFly  = "scan_on_fly"
)

// GetL00Codes возвращает список кодов L00
func (af *AggregationFile) GetL00Codes() []string {
	return af.CodesL00.Codes
}

// GetL01Codes возвращает список кодов L01
func (af *AggregationFile) GetL01Codes() []string {
	return af.CodesL01.Codes
}

// GetL02Codes возвращает список кодов L02
func (af *AggregationFile) GetL02Codes() []string {
	return af.CodesL02.Codes
}

// IsFullAggregation проверяет, требуется ли полная агрегация
func (af *AggregationFile) IsFullAggregation() bool {
	return af.AggregationSettings.Level == AggregationLevelFull
}

// IsPredefinedMode проверяет, заданы ли коды заранее
func (af *AggregationFile) IsPredefinedMode() bool {
	return af.AggregationSettings.Mode == AggregationModePredefined
}

// GetRequiredL01Count возвращает минимально необходимое количество кодов L01 для основной работы
func (af *AggregationFile) GetRequiredL01Count() int {
	// Для режима scan_on_fly коды L01 заранее определены в файле
	if af.AggregationSettings.Mode == AggregationModeScanOnFly {
		return af.CodeDivision.L01All
	}

	// Для режима predefined рассчитываем через L00
	if af.CodeDivision.L00Per01 == 0 {
		return 0
	}
	return af.CodeDivision.L00All / af.CodeDivision.L00Per01
}

// GetRequiredL02Count возвращает минимально необходимое количество кодов L02 для основной работы
func (af *AggregationFile) GetRequiredL02Count() int {
	if !af.IsFullAggregation() || af.CodeDivision.L01Per02 == 0 {
		return 0
	}
	return af.CodeDivision.L01All / af.CodeDivision.L01Per02
}

// FileMetadata представляет метаданные файла агрегации для отображения в интерфейсе
type FileMetadata struct {
	FileName   string    // Имя файла
	FilePath   string    // Полный путь к файлу
	DocumentID string    // ID документа
	GTIN       string    // Код товара
	GTINName   string    // Название товара
	Level      string    // Уровень агрегации (full, box_only)
	Mode       string    // Режим агрегации (predefined, scan_on_fly)
	L00Count   int       // Количество индивидуальных кодов
	L01Count   int       // Количество коробок
	L02Count   int       // Количество паллет
	ModTime    time.Time // Время изменения файла
}
