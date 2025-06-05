// internal/models/settings.go
package models

import (
	"time"
)

// Settings представляет настройки системы
type Settings struct {
	ID                int       `json:"id"`
	DelayBeforeReject int       `json:"delay_before_reject"` // мс
	RejectDuration    int       `json:"reject_duration"`     // мс
	ScanInterval      int       `json:"scan_interval"`       // мс
	UpdatedAt         time.Time `json:"updated_at"`
}

// Значения по умолчанию
const (
	DefaultDelayBeforeReject = 1000 // 1 секунда
	DefaultRejectDuration    = 500  // 0.5 секунды
	DefaultScanInterval      = 100  // 0.1 секунды
)

// NewDefaultSettings создает настройки по умолчанию
func NewDefaultSettings() *Settings {
	return &Settings{
		DelayBeforeReject: DefaultDelayBeforeReject,
		RejectDuration:    DefaultRejectDuration,
		ScanInterval:      DefaultScanInterval,
		UpdatedAt:         time.Now(),
	}
}

// Validate проверяет корректность настроек
func (s *Settings) Validate() bool {
	return s.DelayBeforeReject >= 0 &&
		s.RejectDuration >= 0 &&
		s.ScanInterval >= 0
}
