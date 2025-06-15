package main

import (
	"encoding/xml"
	"fmt"
	"os"

	"ezline/internal/models"
	"ezline/internal/service"
)

func main() {
	fmt.Println("=== ТЕСТ ВАЛИДАТОРА АГРЕГАЦИИ ===")
	fmt.Println()

	// Проверяем, что передан путь к файлу
	if len(os.Args) < 2 {
		fmt.Println("Использование: go run main.go <путь_к_файлу_IN_AGGREGATION>")
		fmt.Println("Пример: go run main.go ../../docs/IN_AGGREGATION_6c58e3d1-46bc-11f0-a20f-e9dbffb879f4.xml")
		return
	}

	filePath := os.Args[1]
	fmt.Printf("Проверяем файл: %s\n\n", filePath)

	// Читаем файл
	data, err := os.ReadFile(filePath)
	if err != nil {
		fmt.Printf("ОШИБКА чтения файла: %v\n", err)
		return
	}

	// Парсим XML
	var af models.AggregationFile
	if err := xml.Unmarshal(data, &af); err != nil {
		fmt.Printf("ОШИБКА парсинга XML: %v\n", err)
		return
	}

	fmt.Printf("Файл успешно загружен:\n")
	fmt.Printf("  DocumentID: %s\n", af.DocumentID)
	fmt.Printf("  GTIN: %s (%s)\n", af.GTIN, af.GTINName)
	fmt.Printf("  Режим агрегации: %s\n", af.AggregationSettings.Level)
	fmt.Printf("  Режим получения кодов: %s\n", af.AggregationSettings.Mode)
	fmt.Printf("  Шаблон L01: %s\n", af.AggregationSettings.L01Template)
	fmt.Printf("\n")

	fmt.Printf("Количественная информация:\n")
	fmt.Printf("  L00 (индивидуальные): %d кодов\n", af.CodeDivision.L00All)
	fmt.Printf("  L01 (коробки): %d кодов\n", af.CodeDivision.L01All)
	fmt.Printf("  L02 (паллеты): %d кодов\n", af.CodeDivision.L02All)
	fmt.Printf("  Товаров в коробку: %d\n", af.CodeDivision.L00Per01)
	fmt.Printf("  Коробок в паллету: %d\n", af.CodeDivision.L01Per02)
	fmt.Printf("\n")

	// Создаем валидатор и проверяем файл
	validator := service.NewAggregationValidator()

	fmt.Println("=== РЕЗУЛЬТАТ ВАЛИДАЦИИ ===")
	if err := validator.ValidateAggregationFile(&af); err != nil {
		fmt.Printf("❌ ОШИБКА ВАЛИДАЦИИ: %v\n", err)
		return
	}

	fmt.Println("✅ ВАЛИДАЦИЯ ПРОЙДЕНА УСПЕШНО!")
	fmt.Println()

	// Дополнительная проверка готовности к обработке
	fmt.Println("=== ПРОВЕРКА ГОТОВНОСТИ К ОБРАБОТКЕ ===")
	if err := validator.ValidateForProcessing(&af); err != nil {
		fmt.Printf("❌ НЕ ГОТОВ К ОБРАБОТКЕ: %v\n", err)
		return
	}

	fmt.Println("✅ ФАЙЛ ГОТОВ К ОБРАБОТКЕ!")
	fmt.Println()

	// Показываем дополнительную информацию
	fmt.Println("=== ДОПОЛНИТЕЛЬНАЯ ИНФОРМАЦИЯ ===")
	fmt.Printf("Полная агрегация: %t\n", af.IsFullAggregation())
	fmt.Printf("Заранее заданные коды: %t\n", af.IsPredefinedMode())
	fmt.Printf("Требуется кодов L01: %d\n", af.GetRequiredL01Count())
	fmt.Printf("Требуется кодов L02: %d\n", af.GetRequiredL02Count())

	l00Codes := af.GetL00Codes()
	l01Codes := af.GetL01Codes()
	l02Codes := af.GetL02Codes()

	fmt.Printf("Фактически кодов L00: %d\n", len(l00Codes))
	fmt.Printf("Фактически кодов L01: %d\n", len(l01Codes))
	fmt.Printf("Фактически кодов L02: %d\n", len(l02Codes))

	if len(l00Codes) > 0 && len(l00Codes) <= 5 {
		fmt.Println("\nПример кодов L00:")
		for i, code := range l00Codes {
			if i >= 3 {
				fmt.Printf("  ... и еще %d кодов\n", len(l00Codes)-3)
				break
			}
			fmt.Printf("  %d. %s\n", i+1, code)
		}
	}

	if len(l01Codes) > 0 && len(l01Codes) <= 5 {
		fmt.Println("\nПример кодов L01:")
		for i, code := range l01Codes {
			if i >= 3 {
				fmt.Printf("  ... и еще %d кодов\n", len(l01Codes)-3)
				break
			}
			fmt.Printf("  %d. %s\n", i+1, code)
		}
	}

	if len(l02Codes) > 0 {
		fmt.Println("\nКоды L02:")
		for i, code := range l02Codes {
			fmt.Printf("  %d. %s\n", i+1, code)
		}
	}
}
