// internal/service/aggregation_validator_test.go
package service

import (
	"fmt"
	"testing"

	"ezline/internal/models"
)

func TestAggregationValidator_ValidateRequiredFields(t *testing.T) {
	validator := NewAggregationValidator()

	tests := []struct {
		name    string
		af      *models.AggregationFile
		wantErr bool
	}{
		{
			name:    "nil файл",
			af:      nil,
			wantErr: true,
		},
		{
			name: "пустой DocumentID",
			af: &models.AggregationFile{
				DocumentID: "",
				Division:   "test-div",
				GTIN:       "test-gtin",
				GTINName:   "test-name",
				LineID:     "test-line",
			},
			wantErr: true,
		},
		{
			name: "валидные обязательные поля",
			af: &models.AggregationFile{
				DocumentID: "test-doc-id",
				Division:   "test-div",
				GTIN:       "test-gtin",
				GTINName:   "test-name",
				LineID:     "test-line",
				CodeDivision: struct {
					L00All   int `xml:"l_00_all"`
					L01All   int `xml:"l_01_all"`
					L02All   int `xml:"l_02_all"`
					L00Per01 int `xml:"l_00_per_01"`
					L01Per02 int `xml:"l_01_per_02"`
				}{
					L00All:   12,
					L01All:   1,
					L02All:   0,
					L00Per01: 12,
					L01Per02: 0,
				},
				AggregationSettings: struct {
					Level       string `xml:"aggregation_level"`
					L01Template string `xml:"l01_template"`
					Mode        string `xml:"aggregation_mode"`
				}{
					Level:       models.AggregationLevelBoxOnly,
					L01Template: models.L01TemplateGroup,
					Mode:        models.AggregationModePredefined,
				},
				CodesL00: struct {
					Codes []string `xml:"code"`
				}{
					Codes: []string{"code1", "code2", "code3", "code4", "code5", "code6", "code7", "code8", "code9", "code10", "code11", "code12"},
				},
				CodesL01: struct {
					Codes []string `xml:"code"`
				}{
					Codes: []string{"l01-code1"},
				},
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validator.ValidateAggregationFile(tt.af)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateAggregationFile() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestAggregationValidator_BoxOnlyMode(t *testing.T) {
	validator := NewAggregationValidator()

	af := &models.AggregationFile{
		DocumentID: "test-doc-id",
		Division:   "test-div",
		GTIN:       "test-gtin",
		GTINName:   "test-name",
		LineID:     "test-line",
		CodeDivision: struct {
			L00All   int `xml:"l_00_all"`
			L01All   int `xml:"l_01_all"`
			L02All   int `xml:"l_02_all"`
			L00Per01 int `xml:"l_00_per_01"`
			L01Per02 int `xml:"l_01_per_02"`
		}{
			L00All:   12,
			L01All:   1,
			L02All:   0, // Должно быть 0 для box_only
			L00Per01: 12,
			L01Per02: 0, // Должно быть 0 для box_only
		},
		AggregationSettings: struct {
			Level       string `xml:"aggregation_level"`
			L01Template string `xml:"l01_template"`
			Mode        string `xml:"aggregation_mode"`
		}{
			Level:       models.AggregationLevelBoxOnly,
			L01Template: models.L01TemplateGroup,
			Mode:        models.AggregationModePredefined,
		},
		CodesL00: struct {
			Codes []string `xml:"code"`
		}{
			Codes: make([]string, 12), // 12 кодов как ожидается
		},
		CodesL01: struct {
			Codes []string `xml:"code"`
		}{
			Codes: []string{"test-l01-code"}, // 1 код L01
		},
	}

	// Заполняем коды L00
	for i := 0; i < 12; i++ {
		af.CodesL00.Codes[i] = fmt.Sprintf("test-l00-code-%d", i)
	}

	err := validator.ValidateAggregationFile(af)
	if err != nil {
		t.Errorf("Ожидался успешная валидация для box_only режима, получена ошибка: %v", err)
	}
}

func TestAggregationValidator_FullMode(t *testing.T) {
	validator := NewAggregationValidator()

	af := &models.AggregationFile{
		DocumentID: "test-doc-id",
		Division:   "test-div",
		GTIN:       "test-gtin",
		GTINName:   "test-name",
		LineID:     "test-line",
		CodeDivision: struct {
			L00All   int `xml:"l_00_all"`
			L01All   int `xml:"l_01_all"`
			L02All   int `xml:"l_02_all"`
			L00Per01 int `xml:"l_00_per_01"`
			L01Per02 int `xml:"l_01_per_02"`
		}{
			L00All:   48, // 48 = 4 * 12
			L01All:   4,  // 4 = 2 * 2
			L02All:   2,  // 2 паллеты
			L00Per01: 12, // 12 товаров в коробку
			L01Per02: 2,  // 2 коробки в паллету
		},
		AggregationSettings: struct {
			Level       string `xml:"aggregation_level"`
			L01Template string `xml:"l01_template"`
			Mode        string `xml:"aggregation_mode"`
		}{
			Level:       models.AggregationLevelFull,
			L01Template: models.L01TemplateGroup,
			Mode:        models.AggregationModePredefined,
		},
		CodesL00: struct {
			Codes []string `xml:"code"`
		}{
			Codes: make([]string, 48),
		},
		CodesL01: struct {
			Codes []string `xml:"code"`
		}{
			Codes: make([]string, 4),
		},
		CodesL02: struct {
			Codes []string `xml:"code"`
		}{
			Codes: make([]string, 2),
		},
	}

	// Заполняем коды без дубликатов
	for i := 0; i < 48; i++ {
		af.CodesL00.Codes[i] = fmt.Sprintf("test-l00-code-%d", i)
	}
	for i := 0; i < 4; i++ {
		af.CodesL01.Codes[i] = fmt.Sprintf("test-l01-code-%d", i)
	}
	for i := 0; i < 2; i++ {
		af.CodesL02.Codes[i] = fmt.Sprintf("test-l02-code-%d", i)
	}

	err := validator.ValidateAggregationFile(af)
	if err != nil {
		t.Errorf("Ожидалась успешная валидация для full режима, получена ошибка: %v", err)
	}
}

func TestAggregationValidator_ScanOnFlyMode(t *testing.T) {
	validator := NewAggregationValidator()

	af := &models.AggregationFile{
		DocumentID: "test-doc-id",
		Division:   "test-div",
		GTIN:       "test-gtin",
		GTINName:   "test-name",
		LineID:     "test-line",
		CodeDivision: struct {
			L00All   int `xml:"l_00_all"`
			L01All   int `xml:"l_01_all"`
			L02All   int `xml:"l_02_all"`
			L00Per01 int `xml:"l_00_per_01"`
			L01Per02 int `xml:"l_01_per_02"`
		}{
			L00All:   0, // Должно быть 0 для scan_on_fly
			L01All:   1,
			L02All:   0,
			L00Per01: 12,
			L01Per02: 0,
		},
		AggregationSettings: struct {
			Level       string `xml:"aggregation_level"`
			L01Template string `xml:"l01_template"`
			Mode        string `xml:"aggregation_mode"`
		}{
			Level:       models.AggregationLevelBoxOnly,
			L01Template: models.L01TemplateGroup,
			Mode:        models.AggregationModeScanOnFly,
		},
		CodesL00: struct {
			Codes []string `xml:"code"`
		}{
			Codes: []string{}, // Пустой срез для scan_on_fly
		},
		CodesL01: struct {
			Codes []string `xml:"code"`
		}{
			Codes: []string{"test-l01-code"},
		},
	}

	err := validator.ValidateAggregationFile(af)
	if err != nil {
		t.Errorf("Ожидалась успешная валидация для scan_on_fly режима, получена ошибка: %v", err)
	}
}

func TestAggregationValidator_MathematicalErrors(t *testing.T) {
	validator := NewAggregationValidator()

	// Тест неправильной математики для predefined режима
	af := &models.AggregationFile{
		DocumentID: "test-doc-id",
		Division:   "test-div",
		GTIN:       "test-gtin",
		GTINName:   "test-name",
		LineID:     "test-line",
		CodeDivision: struct {
			L00All   int `xml:"l_00_all"`
			L01All   int `xml:"l_01_all"`
			L02All   int `xml:"l_02_all"`
			L00Per01 int `xml:"l_00_per_01"`
			L01Per02 int `xml:"l_01_per_02"`
		}{
			L00All:   10, // Неправильно: должно быть 12 (1 * 12)
			L01All:   1,
			L02All:   0,
			L00Per01: 12,
			L01Per02: 0,
		},
		AggregationSettings: struct {
			Level       string `xml:"aggregation_level"`
			L01Template string `xml:"l01_template"`
			Mode        string `xml:"aggregation_mode"`
		}{
			Level:       models.AggregationLevelBoxOnly,
			L01Template: models.L01TemplateGroup,
			Mode:        models.AggregationModePredefined,
		},
	}

	err := validator.ValidateAggregationFile(af)
	if err == nil {
		t.Errorf("Ожидалась ошибка математической консистентности")
	}
}
