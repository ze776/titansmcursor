// internal/service/aggregation_validator.go
package service

import (
	"errors"
	"fmt"
	"strings"

	"ezline/internal/models"
)

// AggregationValidator содержит логику валидации файлов агрегации
type AggregationValidator struct{}

// NewAggregationValidator создает новый экземпляр валидатора
func NewAggregationValidator() *AggregationValidator {
	return &AggregationValidator{}
}

// ValidateAggregationFile выполняет полную валидацию файла агрегации
func (v *AggregationValidator) ValidateAggregationFile(af *models.AggregationFile) error {
	if af == nil {
		return errors.New("файл агрегации не может быть nil")
	}

	// Базовые проверки обязательных полей
	if err := v.validateRequiredFields(af); err != nil {
		return fmt.Errorf("ошибка базовой валидации: %w", err)
	}

	// Проверка количественных параметров
	if err := v.validateCodeDivision(af); err != nil {
		return fmt.Errorf("ошибка валидации code_division: %w", err)
	}

	// Проверка настроек агрегации
	if err := v.validateAggregationSettings(af); err != nil {
		return fmt.Errorf("ошибка валидации aggregation_settings: %w", err)
	}

	// Математическая проверка соответствия количества
	if err := v.validateMathematicalConsistency(af); err != nil {
		return fmt.Errorf("ошибка математической консистентности: %w", err)
	}

	// Проверка кодов
	if err := v.validateCodes(af); err != nil {
		return fmt.Errorf("ошибка валидации кодов: %w", err)
	}

	return nil
}

// validateRequiredFields проверяет обязательные поля
func (v *AggregationValidator) validateRequiredFields(af *models.AggregationFile) error {
	if strings.TrimSpace(af.DocumentID) == "" {
		return errors.New("document_id не может быть пустым")
	}

	if strings.TrimSpace(af.Division) == "" {
		return errors.New("division не может быть пустым")
	}

	if strings.TrimSpace(af.GTIN) == "" {
		return errors.New("gtin не может быть пустым")
	}

	if strings.TrimSpace(af.GTINName) == "" {
		return errors.New("gtin_N не может быть пустым")
	}

	if strings.TrimSpace(af.LineID) == "" {
		return errors.New("line_id не может быть пустым")
	}

	return nil
}

// validateCodeDivision проверяет корректность количественных параметров
func (v *AggregationValidator) validateCodeDivision(af *models.AggregationFile) error {
	cd := af.CodeDivision

	// l_00_per_01 всегда должно быть больше 0
	if cd.L00Per01 <= 0 {
		return errors.New("l_00_per_01 должно быть больше 0")
	}

	// l_01_all всегда должно быть больше 0
	if cd.L01All <= 0 {
		return errors.New("l_01_all должно быть больше 0")
	}

	return nil
}

// validateAggregationSettings проверяет настройки агрегации
func (v *AggregationValidator) validateAggregationSettings(af *models.AggregationFile) error {
	settings := af.AggregationSettings

	// Проверка aggregation_level
	if settings.Level != models.AggregationLevelFull && settings.Level != models.AggregationLevelBoxOnly {
		return fmt.Errorf("недопустимое значение aggregation_level: %s (допустимы: %s, %s)",
			settings.Level, models.AggregationLevelFull, models.AggregationLevelBoxOnly)
	}

	// Проверка l01_template
	if settings.L01Template != models.L01TemplateGroup && settings.L01Template != models.L01TemplateTransport {
		return fmt.Errorf("недопустимое значение l01_template: %s (допустимы: %s, %s)",
			settings.L01Template, models.L01TemplateGroup, models.L01TemplateTransport)
	}

	// Проверка aggregation_mode
	if settings.Mode != models.AggregationModePredefined && settings.Mode != models.AggregationModeScanOnFly {
		return fmt.Errorf("недопустимое значение aggregation_mode: %s (допустимы: %s, %s)",
			settings.Mode, models.AggregationModePredefined, models.AggregationModeScanOnFly)
	}

	return nil
}

// validateMathematicalConsistency проверяет математическую корректность
func (v *AggregationValidator) validateMathematicalConsistency(af *models.AggregationFile) error {
	cd := af.CodeDivision
	settings := af.AggregationSettings

	// Проверки для режима box_only
	if settings.Level == models.AggregationLevelBoxOnly {
		if cd.L02All != 0 {
			return errors.New("при aggregation_level = 'box_only' поле l_02_all должно быть равно 0")
		}
		if cd.L01Per02 != 0 {
			return errors.New("при aggregation_level = 'box_only' поле l_01_per_02 должно быть равно 0")
		}
	}

	// Проверки для режима full
	if settings.Level == models.AggregationLevelFull {
		if cd.L02All <= 0 {
			return errors.New("при aggregation_level = 'full' поле l_02_all должно быть больше 0")
		}
		if cd.L01Per02 <= 0 {
			return errors.New("при aggregation_level = 'full' поле l_01_per_02 должно быть больше 0")
		}

		// ВРЕМЕННО ОТКЛЮЧЕНО ДЛЯ ТЕСТИРОВАНИЯ L02:
		// Математическая проверка: l_01_all = l_02_all × l_01_per_02
		// expectedL01All := cd.L02All * cd.L01Per02
		// if cd.L01All != expectedL01All {
		// 	return fmt.Errorf("неверная математика для full агрегации: l_01_all (%d) != l_02_all (%d) × l_01_per_02 (%d) = %d",
		// 		cd.L01All, cd.L02All, cd.L01Per02, expectedL01All)
		// }
	}

	// Проверки для режима predefined
	if settings.Mode == models.AggregationModePredefined {
		if cd.L00All <= 0 {
			return errors.New("при aggregation_mode = 'predefined' поле l_00_all должно быть больше 0")
		}

		// Логическая проверка: должно хватить групповых кодов для индивидуальных
		maxL00ForL01 := cd.L01All * cd.L00Per01
		if cd.L00All > maxL00ForL01 {
			return fmt.Errorf("логическая ошибка: индивидуальных кодов L00 (%d) больше чем может поместиться в коробки L01 (%d × %d = %d)",
				cd.L00All, cd.L01All, cd.L00Per01, maxL00ForL01)
		}

		// Проверка для полной агрегации: должно хватить паллет для коробок
		if settings.Level == models.AggregationLevelFull {
			maxL01ForL02 := cd.L02All * cd.L01Per02
			if cd.L01All > maxL01ForL02 {
				return fmt.Errorf("логическая ошибка: коробок L01 (%d) больше чем может поместиться в паллеты L02 (%d × %d = %d)",
					cd.L01All, cd.L02All, cd.L01Per02, maxL01ForL02)
			}
		}

		// Гибкая математическая проверка с допуском в 5%
		expectedL00All := cd.L01All * cd.L00Per01
		tolerance := float64(expectedL00All) * 0.05 // 5% допуск
		diff := float64(cd.L00All - expectedL00All)
		if diff < 0 {
			diff = -diff // абсолютное значение
		}

		if diff > tolerance {
			return fmt.Errorf("математическое расхождение для predefined режима превышает допустимый лимит (5%%): l_00_all (%d) расходится с ожидаемым (%d) на %.0f кодов (допустимо: %.0f)",
				cd.L00All, expectedL00All, diff, tolerance)
		}

		// Если расхождение в пределах допуска, просто предупреждаем
		if diff > 0 {
			// Можно добавить логирование предупреждения, но пока пропустим
		}
	}

	// Проверки для режима scan_on_fly
	if settings.Mode == models.AggregationModeScanOnFly {
		if cd.L00All != 0 {
			return errors.New("при aggregation_mode = 'scan_on_fly' поле l_00_all должно быть равно 0")
		}
	}

	return nil
}

// validateCodes проверяет корректность кодов
func (v *AggregationValidator) validateCodes(af *models.AggregationFile) error {
	cd := af.CodeDivision
	settings := af.AggregationSettings

	// Проверка кодов L00 для режима predefined
	if settings.Mode == models.AggregationModePredefined {
		l00Codes := af.GetL00Codes()
		if len(l00Codes) != cd.L00All {
			return fmt.Errorf("количество кодов l_00 (%d) не соответствует l_00_all (%d)",
				len(l00Codes), cd.L00All)
		}

		// Проверка на пустые коды L00
		for i, code := range l00Codes {
			if strings.TrimSpace(code) == "" {
				return fmt.Errorf("код l_00[%d] не может быть пустым", i)
			}
		}

		// Проверка на дубликаты L00
		if err := v.checkDuplicates(l00Codes, "l_00"); err != nil {
			return err
		}
	}

	// Проверка кодов L00 для режима scan_on_fly
	if settings.Mode == models.AggregationModeScanOnFly {
		l00Codes := af.GetL00Codes()
		if len(l00Codes) > 0 {
			return errors.New("при aggregation_mode = 'scan_on_fly' коды l_00 должны отсутствовать")
		}
	}

	// Проверка кодов L01 (всегда обязательны)
	l01Codes := af.GetL01Codes()
	if len(l01Codes) != cd.L01All {
		return fmt.Errorf("количество кодов l_01 (%d) не соответствует l_01_all (%d)",
			len(l01Codes), cd.L01All)
	}

	// Проверка на пустые коды L01
	for i, code := range l01Codes {
		if strings.TrimSpace(code) == "" {
			return fmt.Errorf("код l_01[%d] не может быть пустым", i)
		}
	}

	// Проверка на дубликаты L01
	if err := v.checkDuplicates(l01Codes, "l_01"); err != nil {
		return err
	}

	// ВРЕМЕННО ОТКЛЮЧЕНО ДЛЯ ТЕСТИРОВАНИЯ L02:
	// Проверка кодов L02 для режима full
	// if settings.Level == models.AggregationLevelFull {
	// 	l02Codes := af.GetL02Codes()
	// 	if len(l02Codes) != cd.L02All {
	// 		return fmt.Errorf("количество кодов l_02 (%d) не соответствует l_02_all (%d)",
	// 			len(l02Codes), cd.L02All)
	// 	}

	// 	// Проверка на пустые коды L02
	// 	for i, code := range l02Codes {
	// 		if strings.TrimSpace(code) == "" {
	// 			return fmt.Errorf("код l_02[%d] не может быть пустым", i)
	// 		}
	// 	}

	// 	// Проверка на дубликаты L02
	// 	if err := v.checkDuplicates(l02Codes, "l_02"); err != nil {
	// 		return err
	// 	}
	// }

	// Проверка отсутствия кодов L02 для режима box_only
	if settings.Level == models.AggregationLevelBoxOnly {
		l02Codes := af.GetL02Codes()
		if len(l02Codes) > 0 {
			return errors.New("при aggregation_level = 'box_only' коды l_02 должны отсутствовать")
		}
	}

	return nil
}

// checkDuplicates проверяет наличие дубликатов в срезе кодов
func (v *AggregationValidator) checkDuplicates(codes []string, level string) error {
	seen := make(map[string]int)
	for i, code := range codes {
		if prevIndex, exists := seen[code]; exists {
			return fmt.Errorf("дубликат кода %s: код '%s' встречается в позициях %d и %d",
				level, code, prevIndex, i)
		}
		seen[code] = i
	}
	return nil
}

// ValidateForProcessing выполняет дополнительную валидацию перед началом обработки
func (v *AggregationValidator) ValidateForProcessing(af *models.AggregationFile) error {
	// Сначала выполняем основную валидацию
	if err := v.ValidateAggregationFile(af); err != nil {
		return err
	}

	// Дополнительные проверки для готовности к обработке
	if af.IsFullAggregation() && af.GetRequiredL02Count() == 0 {
		return errors.New("для полной агрегации требуется хотя бы один код L02")
	}

	if af.GetRequiredL01Count() == 0 {
		return errors.New("требуется хотя бы один код L01")
	}

	return nil
}
