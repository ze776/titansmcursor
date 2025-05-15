// internal/config/config.go
package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Config представляет конфигурацию приложения
type Config struct {
	// Пути
	DataDir     string `json:"data_dir"`
	IncomingDir string `json:"incoming_dir"`
	OutgoingDir string `json:"outgoing_dir"`
	ArchiveDir  string `json:"archive_dir"` // Добавляем директорию архива

	// Настройки сервера
	ServerPort string `json:"server_port"`

	// Настройки устройств
	CameraAddress     string `json:"camera_address"`
	CameraScanCommand string `json:"camera_scan_command"`
	PLCAddress        string `json:"plc_address"`
	SensorAddress     uint16 `json:"sensor_address"`
	RejectorAddress   uint16 `json:"rejector_address"`

	// Настройки сканирования
	ScanDelay         int `json:"scan_delay"`
	RejectionDuration int `json:"rejection_duration"`
}

// LoadConfig загружает конфигурацию из файла
func LoadConfig(configPath string) (*Config, error) {
	// Проверяем, существует ли файл
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		// Создаем конфигурацию по умолчанию
		config := &Config{
			DataDir:           "data",
			IncomingDir:       filepath.Join("data", "incoming"),
			OutgoingDir:       filepath.Join("data", "outgoing"),
			ArchiveDir:        filepath.Join("data", "archive"),
			ServerPort:        "8080",
			CameraAddress:     "127.0.0.1:2001",
			CameraScanCommand: " ",
			PLCAddress:        "127.0.0.1:502",
			SensorAddress:     0,
			RejectorAddress:   0,
			ScanDelay:         45,
			RejectionDuration: 100,
		}

		// Сохраняем конфигурацию
		if err := SaveConfig(configPath, config); err != nil {
			return nil, err
		}

		return config, nil
	}

	// Читаем файл
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, err
	}

	// Разбираем JSON
	var config Config
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, err
	}

	return &config, nil
}

// SaveConfig сохраняет конфигурацию в файл
func SaveConfig(configPath string, config *Config) error {
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(configPath, data, 0644)
}
