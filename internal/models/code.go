// internal/models/code.go
package models

import (
	"time"
)

// Статусы кода
const (
	CodeStatusNotScanned = "not_scanned" // Не отсканирован
	CodeStatusScanned    = "scanned"     // Отсканирован
	CodeStatusRejected   = "rejected"    // Отбракован
)

// Code представляет код маркировки
type Code struct {
	Value     string    // Значение кода маркировки
	TaskID    string    // Идентификатор задания
	Status    string    // Статус кода
	ScannedAt time.Time // Время сканирования
}

// NewCode создает новый код
func NewCode(value, taskID string) *Code {
	return &Code{
		Value:  value,
		TaskID: taskID,
		Status: CodeStatusNotScanned,
	}
}
