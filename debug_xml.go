package main

import (
	"encoding/xml"
	"fmt"
	"os"

	"ezline/internal/models"
	"ezline/internal/service"
)

func main() {
	// Читаем XML файл
	xmlData, err := os.ReadFile("data/incoming/IN_AGGREGATION_6c58e3d1-46bc-11f0-a20f-e9dbffb879f4.xml")
	if err != nil {
		fmt.Printf("Ошибка чтения файла: %v\n", err)
		return
	}

	// Парсим XML
	var af models.AggregationFile
	err = xml.Unmarshal(xmlData, &af)
	if err != nil {
		fmt.Printf("Ошибка парсинга XML: %v\n", err)
		return
	}

	// Выводим основную информацию
	fmt.Printf("=== ОСНОВНАЯ ИНФОРМАЦИЯ ===\n")
	fmt.Printf("Document ID: %s\n", af.DocumentID)
	fmt.Printf("GTIN: %s\n", af.GTIN)
	fmt.Printf("Division: %s\n", af.Division)

	// Выводим code_division
	fmt.Printf("\n=== CODE DIVISION ===\n")
	fmt.Printf("L00All: %d\n", af.CodeDivision.L00All)
	fmt.Printf("L01All: %d\n", af.CodeDivision.L01All)
	fmt.Printf("L02All: %d\n", af.CodeDivision.L02All)
	fmt.Printf("L00Per01: %d\n", af.CodeDivision.L00Per01)
	fmt.Printf("L01Per02: %d\n", af.CodeDivision.L01Per02)

	// Выводим настройки агрегации
	fmt.Printf("\n=== AGGREGATION SETTINGS ===\n")
	fmt.Printf("Level: '%s'\n", af.AggregationSettings.Level)
	fmt.Printf("L01Template: '%s'\n", af.AggregationSettings.L01Template)
	fmt.Printf("Mode: '%s'\n", af.AggregationSettings.Mode)

	// Проверяем коды
	fmt.Printf("\n=== КОДЫ ===\n")
	l00Codes := af.GetL00Codes()
	l01Codes := af.GetL01Codes()
	l02Codes := af.GetL02Codes()

	fmt.Printf("Количество кодов L00: %d\n", len(l00Codes))
	fmt.Printf("Количество кодов L01: %d\n", len(l01Codes))
	fmt.Printf("Количество кодов L02: %d\n", len(l02Codes))

	// Показываем первые несколько кодов L01
	if len(l01Codes) > 0 {
		fmt.Printf("Первые 3 кода L01:\n")
		for i := 0; i < 3 && i < len(l01Codes); i++ {
			fmt.Printf("  [%d]: %s\n", i, l01Codes[i])
		}
	}

	// Тестируем функции
	fmt.Printf("\n=== ФУНКЦИИ ===\n")
	fmt.Printf("GetRequiredL01Count(): %d\n", af.GetRequiredL01Count())
	fmt.Printf("GetRequiredL02Count(): %d\n", af.GetRequiredL02Count())
	fmt.Printf("IsFullAggregation(): %v\n", af.IsFullAggregation())
	fmt.Printf("IsPredefinedMode(): %v\n", af.IsPredefinedMode())

	// Тестируем валидацию
	fmt.Printf("\n=== ВАЛИДАЦИЯ ===\n")
	validator := service.NewAggregationValidator()

	err = validator.ValidateAggregationFile(&af)
	if err != nil {
		fmt.Printf("Ошибка при ValidateAggregationFile: %v\n", err)
	} else {
		fmt.Printf("ValidateAggregationFile: OK\n")
	}

	err = validator.ValidateForProcessing(&af)
	if err != nil {
		fmt.Printf("Ошибка при ValidateForProcessing: %v\n", err)
	} else {
		fmt.Printf("ValidateForProcessing: OK\n")
	}
}
