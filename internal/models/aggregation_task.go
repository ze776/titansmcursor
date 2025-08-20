// internal/models/aggregation_task.go
package models

import "time"

// Статусы задач агрегации
const (
	AggregationStatusPending    = "pending"    // Ожидает обработки
	AggregationStatusProcessing = "processing" // В процессе агрегации
	AggregationStatusCompleted  = "completed"  // Завершена
	AggregationStatusError      = "error"      // Ошибка
	AggregationStatusPaused     = "paused"     // Приостановлена
)

// Статусы кодов агрегации
const (
	AggregationCodeStatusPending   = "pending"   // Ожидает использования
	AggregationCodeStatusUsed      = "used"      // Использован в агрегате
	AggregationCodeStatusDestroyed = "destroyed" // Агрегат разрушен
)

// Уровни кодов агрегации
const (
	CodeLevelL00 = "l_00" // Индивидуальные коды
	CodeLevelL01 = "l_01" // Групповые упаковки
	CodeLevelL02 = "l_02" // Транспортные упаковки
)

// AggregationTask представляет задачу агрегации
type AggregationTask struct {
	ID         string `db:"id" json:"id"`
	DocumentID string `db:"document_id" json:"document_id"`
	Status     string `db:"status" json:"status"`

	// Базовая информация из файла
	Division         string `db:"division" json:"division"`
	DestinationN     string `db:"destination_n" json:"destination_n"`
	ManufacturerName string `db:"manufacturer_name" json:"manufacturer_name"`
	ManufacturerINN  string `db:"manufacturer_inn" json:"manufacturer_inn"`
	Data             string `db:"data" json:"data"`
	Batch            string `db:"batch" json:"batch"`
	GTINName         string `db:"gtin_name" json:"gtin_name"`
	GTIN             string `db:"gtin" json:"gtin"`
	GTINGroup        string `db:"gtin_group" json:"gtin_group"`
	LineID           string `db:"line_id" json:"line_id"`

	// Настройки из файла
	Level       string `db:"level" json:"level"`               // box_only|full
	L01Template string `db:"l01_template" json:"l01_template"` // group|transport
	Mode        string `db:"mode" json:"mode"`                 // predefined|scan_on_fly

	// Количественная информация
	L00All   int `db:"l_00_all" json:"l_00_all"`
	L01All   int `db:"l_01_all" json:"l_01_all"`
	L02All   int `db:"l_02_all" json:"l_02_all"`
	L00Per01 int `db:"l_00_per_01" json:"l_00_per_01"`
	L01Per02 int `db:"l_01_per_02" json:"l_01_per_02"`

	// Прогресс выполнения
	L00Processed int `db:"l_00_processed" json:"l_00_processed"` // Обработано L00 кодов
	L01Created   int `db:"l_01_created" json:"l_01_created"`     // Создано L01 агрегатов
	L02Created   int `db:"l_02_created" json:"l_02_created"`     // Создано L02 агрегатов

	CreatedAt  time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt  time.Time  `db:"updated_at" json:"updated_at"`
	StartedAt  *time.Time `db:"started_at" json:"started_at"`
	FinishedAt *time.Time `db:"finished_at" json:"finished_at"`
}

// AggregationCode представляет код для агрегации
type AggregationCode struct {
	ID           int        `db:"id" json:"id"`
	TaskID       string     `db:"task_id" json:"task_id"`
	Code         string     `db:"code" json:"code"`
	Level        string     `db:"level" json:"level"`                   // l_00|l_01|l_02
	Status       string     `db:"status" json:"status"`                 // pending|used|destroyed
	ParentCodeID *int       `db:"parent_code_id" json:"parent_code_id"` // Ссылка на родительский код (для простоты MVP)
	CreatedAt    time.Time  `db:"created_at" json:"created_at"`
	UsedAt       *time.Time `db:"used_at" json:"used_at"`
}

// NewAggregationTask создает новую задачу агрегации из файла
func NewAggregationTask(af *AggregationFile) *AggregationTask {
	return &AggregationTask{
		ID:         af.DocumentID,
		DocumentID: af.DocumentID,
		Status:     AggregationStatusPending,

		// Базовая информация
		Division:         af.Division,
		DestinationN:     af.DestinationN,
		ManufacturerName: af.ManufacturerName,
		ManufacturerINN:  af.ManufacturerINN,
		Data:             af.Data,
		Batch:            af.Batch,
		GTINName:         af.GTINName,
		GTIN:             af.GTIN,
		GTINGroup:        af.GTINGroup,
		LineID:           af.LineID,

		// Настройки агрегации
		Level:       af.AggregationSettings.Level,
		L01Template: af.AggregationSettings.L01Template,
		Mode:        af.AggregationSettings.Mode,

		// Количественная информация
		L00All:   af.CodeDivision.L00All,
		L01All:   af.CodeDivision.L01All,
		L02All:   af.CodeDivision.L02All,
		L00Per01: af.CodeDivision.L00Per01,
		L01Per02: af.CodeDivision.L01Per02,

		// Прогресс (изначально 0)
		L00Processed: 0,
		L01Created:   0,
		L02Created:   0,

		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
}

// NewAggregationCode создает новый код агрегации
func NewAggregationCode(taskID, code, level string) *AggregationCode {
	return &AggregationCode{
		TaskID:    taskID,
		Code:      code,
		Level:     level,
		Status:    AggregationCodeStatusPending,
		CreatedAt: time.Now(),
	}
}

// IsCompleted проверяет, завершена ли задача агрегации
func (at *AggregationTask) IsCompleted() bool {
	return at.Status == AggregationStatusCompleted
}

// IsProcessing проверяет, выполняется ли задача в данный момент
func (at *AggregationTask) IsProcessing() bool {
	return at.Status == AggregationStatusProcessing
}

// CanStart проверяет, можно ли запустить задачу
func (at *AggregationTask) CanStart() bool {
	return at.Status == AggregationStatusPending || at.Status == AggregationStatusPaused
}

// GetProgressPercent возвращает процент выполнения задачи
func (at *AggregationTask) GetProgressPercent() float64 {
	if at.L00All == 0 {
		return 0
	}
	return float64(at.L00Processed) / float64(at.L00All) * 100
}

// IsAvailable проверяет, доступен ли код для использования
func (ac *AggregationCode) IsAvailable() bool {
	return ac.Status == AggregationCodeStatusPending
}

// IsUsed проверяет, использован ли код
func (ac *AggregationCode) IsUsed() bool {
	return ac.Status == AggregationCodeStatusUsed
}

// HasParent проверяет, привязан ли код к родительскому
func (ac *AggregationCode) HasParent() bool {
	return ac.ParentCodeID != nil
}
