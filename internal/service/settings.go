// internal/service/settings.go
package service

import (
	"errors"
	"sync"

	"ezline/internal/db"
	"ezline/internal/models"
)

// SettingsManager управляет настройками системы
type SettingsManager struct {
	db      *db.Database
	cache   *models.Settings
	mu      sync.RWMutex
	updated chan struct{}
}

// NewSettingsManager создает новый менеджер настроек
func NewSettingsManager(database *db.Database) (*SettingsManager, error) {
	sm := &SettingsManager{
		db:      database,
		updated: make(chan struct{}, 1),
	}

	// Загружаем настройки из БД
	settings, err := database.GetSettings()
	if err != nil {
		return nil, err
	}

	sm.cache = settings
	return sm, nil
}

// Get возвращает текущие настройки из кэша
func (sm *SettingsManager) Get() *models.Settings {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	// Создаем копию для безопасности
	settings := *sm.cache
	return &settings
}

// Update обновляет настройки
func (sm *SettingsManager) Update(settings *models.Settings) error {
	// Валидация
	if !settings.Validate() {
		return errors.New("некорректные настройки")
	}

	// Обновляем в БД
	if err := sm.db.UpdateSettings(settings); err != nil {
		return err
	}

	// Обновляем кэш
	sm.mu.Lock()
	sm.cache = settings
	sm.mu.Unlock()

	// Уведомляем об изменении
	select {
	case sm.updated <- struct{}{}:
	default:
	}

	return nil
}

// Subscribe возвращает канал для получения уведомлений об изменениях
func (sm *SettingsManager) Subscribe() <-chan struct{} {
	return sm.updated
}

// Reload перезагружает настройки из БД
func (sm *SettingsManager) Reload() error {
	settings, err := sm.db.GetSettings()
	if err != nil {
		return err
	}

	sm.mu.Lock()
	sm.cache = settings
	sm.mu.Unlock()

	return nil
}
