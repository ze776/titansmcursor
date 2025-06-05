// internal/models/task.go
package models

import (
	"time"
)

// Статусы задания
const (
	StatusNew       = "new"       // Новое задание
	StatusActive    = "active"    // Активное (в процессе)
	StatusCompleted = "completed" // Завершено
)

// Типы источников данных
const (
	SourceTypeFile   = "file"   // Из файла
	SourceTypeAPI    = "api"    // Через API
	SourceTypeManual = "manual" // Ручной ввод
)

// Task представляет задание по обработке кодов
type Task struct {
	ID            string     // Идентификатор задания
	GTIN          string     // Код товара
	GTINName      string     // Название продукта
	Date          string     // Дата производства
	BatchNumber   string     // Номер партии
	TotalCodes    int        // Всего кодов
	SourceType    string     // Тип источника данных (file/api/manual)
	Status        string     // Статус задания
	CreatedAt     time.Time  // Время создания
	StartedAt     *time.Time // Время начала (nullable)
	CompletedAt   *time.Time // Время завершения (nullable)
	ScannedCodes  int        // Количество отсканированных кодов
	RejectedCodes int        // Количество отбракованных кодов
}

// NewTask создает новое задание с указанными параметрами
func NewTask(id, gtin, gtinName, date, batchNumber string, totalCodes int, sourceType string) *Task {
	return &Task{
		ID:            id,
		GTIN:          gtin,
		GTINName:      gtinName,
		Date:          date,
		BatchNumber:   batchNumber,
		TotalCodes:    totalCodes,
		SourceType:    sourceType,
		Status:        StatusNew,
		CreatedAt:     time.Now(),
		ScannedCodes:  0,
		RejectedCodes: 0,
	}
}

// NewTaskFromFile создает задание из файла
func NewTaskFromFile(id, gtin, gtinName, date, batchNumber string, totalCodes int) *Task {
	return NewTask(id, gtin, gtinName, date, batchNumber, totalCodes, SourceTypeFile)
}

// NewTaskFromAPI создает задание через API
func NewTaskFromAPI(id, gtin, gtinName, date, batchNumber string, totalCodes int) *Task {
	return NewTask(id, gtin, gtinName, date, batchNumber, totalCodes, SourceTypeAPI)
}

// NewTaskFromManual создает задание вручную
func NewTaskFromManual(id, gtin, gtinName, date, batchNumber string, totalCodes int) *Task {
	return NewTask(id, gtin, gtinName, date, batchNumber, totalCodes, SourceTypeManual)
}

// IsFromFile проверяет создано ли задание из файла
func (t *Task) IsFromFile() bool {
	return t.SourceType == SourceTypeFile
}

// IsFromAPI проверяет создано ли задание через API
func (t *Task) IsFromAPI() bool {
	return t.SourceType == SourceTypeAPI
}

// IsFromManual проверяет создано ли задание вручную
func (t *Task) IsFromManual() bool {
	return t.SourceType == SourceTypeManual
}
