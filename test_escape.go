package main

import (
	"fmt"
	"strings"
	"time"
)

// AggregationResult представляет результат агрегации
type AggregationResult struct {
	Codes     []string
	Timestamp time.Time
	BoxID     string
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

func main() {
	// Тестовые данные с кавычками
	testResult := &AggregationResult{
		Codes: []string{
			`0104680156410005215HJfK9CK;m"U693zQDC`,
			`CODE123"TEST"456`,
			`NORMALCODE789`,
			`ANOTHER"QUOTE"CODE`,
		},
		Timestamp: time.Now(),
		BoxID:     `BOX"TEST"123`,
	}

	fmt.Println("=== ТЕСТ ЭКРАНИРОВАНИЯ КАВЫЧЕК ===")
	fmt.Println("Исходные коды:")
	for i, code := range testResult.Codes {
		fmt.Printf("  %d. %s\n", i+1, code)
	}

	fmt.Println("\nГенерируемая этикетка:")
	fmt.Println("---")
	label := generateBoxLabel(testResult)
	fmt.Println(label)
	fmt.Println("---")

	fmt.Println("\nПроверяем экранирование:")
	for i, code := range testResult.Codes {
		original := code
		escaped := escapeTSPLQuotes(code)
		if original != escaped {
			fmt.Printf("  %d. ИЗМЕНЕНО: '%s' -> '%s'\n", i+1, original, escaped)
		} else {
			fmt.Printf("  %d. БЕЗ ИЗМЕНЕНИЙ: '%s'\n", i+1, original)
		}
	}
}
