// internal/models/product.go
package models

import (
	"time"
)

// Product представляет продукт в системе контроля качества
type Product struct {
	Code      string    // Код маркировки продукта
	ScannedAt time.Time // Время когда датчик зафиксировал продукт
	Status    string    // Статус продукта
	TaskID    string    // ID задания (для связи с заданием)
}

// Статусы продукта
const (
	ProductStatusDetected = "detected" // Обнаружен датчиком
	ProductStatusScanned  = "scanned"  // Код успешно отсканирован
	ProductStatusRejected = "rejected" // Отбракован оператором
	ProductStatusInvalid  = "invalid"  // Невалидный код
)

// NewProduct создает новый продукт
func NewProduct(code string, taskID string) *Product {
	return &Product{
		Code:      code,
		ScannedAt: time.Now(), // время когда датчик сработал
		Status:    ProductStatusDetected,
		TaskID:    taskID,
	}
}

// IsValid проверяет валидность кода продукта
func (p *Product) IsValid() bool {
	return p.Code != "" && len(p.Code) == 31 // DataMatrix код должен быть 31 символ
}

// MarkAsScanned отмечает продукт как успешно отсканированный
func (p *Product) MarkAsScanned() {
	p.Status = ProductStatusScanned
}

// MarkAsRejected отмечает продукт как отбракованный
func (p *Product) MarkAsRejected() {
	p.Status = ProductStatusRejected
}

// MarkAsInvalid отмечает продукт как невалидный
func (p *Product) MarkAsInvalid() {
	p.Status = ProductStatusInvalid
}
