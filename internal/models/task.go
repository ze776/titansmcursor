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

// Task представляет задание по обработке файла с кодами
type Task struct {
	ID            string    // Идентификатор задания (из файла)
	GTIN          string    // Код товара
	Date          string    // Дата производства
	BatchNumber   string    // Номер партии
	TotalCodes    int       // Всего кодов
	FilePath      string    // Путь к исходному файлу
	Status        string    // Статус задания
	CreatedAt     time.Time // Время создания
	StartedAt     time.Time // Время начала
	CompletedAt   time.Time // Время завершения
	ScannedCodes  int       // Количество отсканированных кодов
	RejectedCodes int       // Количество отбракованных кодов
}

// NewTask создает новое задание
func NewTask(id, gtin, date, batchNumber string, totalCodes int, filePath string) *Task {
	return &Task{
		ID:            id,
		GTIN:          gtin,
		Date:          date,
		BatchNumber:   batchNumber,
		TotalCodes:    totalCodes,
		FilePath:      filePath,
		Status:        StatusNew,
		CreatedAt:     time.Now(),
		ScannedCodes:  0,
		RejectedCodes: 0,
	}
}
