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

	// Настройки логирования
	LogLevel string `json:"log_level"`

	// Идентификатор линии
	LineID string `json:"line_id"`

	// Настройки сервера
	ServerPort string `json:"server_port"`

	// Настройки устройств
	CameraAddress      string `json:"camera_address"`
	CameraScanCommand  string `json:"camera_scan_command"`
	CameraAnswerNoRead string `json:"camera_answer_noread"`
	PrinterAddress     string `json:"printer_address"` // Добавляем адрес принтера
	PLCAddress         string `json:"plc_address"`
	SensorAddress      uint16 `json:"sensor_address"`   // Изменено на uint16
	RejectorAddress    uint16 `json:"rejector_address"` // Изменено на uint16
	GreenLampAddress   uint16 `json:"green_lamp_address"`
	RedLampAddress     uint16 `json:"red_lamp_address"`

	// Настройки сканирования
	ScanDelay         int `json:"scan_delay"`
	RejectorDelay     int `json:"rejector_delay"` // Новое поле
	RejectionDuration int `json:"rejection_duration"`
	CodeLength        int `json:"code_length"` // Длина кода для валидации
}

// LoadConfig загружает конфигурацию из файла
func LoadConfig(configPath string) (*Config, error) {
	// Проверяем, существует ли файл
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		// Создаем конфигурацию по умолчанию
		config := &Config{
			DataDir:            "data",
			IncomingDir:        filepath.Join("data", "incoming"),
			OutgoingDir:        filepath.Join("data", "outgoing"),
			ArchiveDir:         filepath.Join("data", "archive"),
			LogLevel:           "info", // Уровень по умолчанию
			LineID:             "698be13a-3ada-11f0-ae19-005056aed1c1",
			ServerPort:         "8080",
			CameraAddress:      "127.0.0.1:2001",
			CameraScanCommand:  " ",
			CameraAnswerNoRead: "NoRead",
			PrinterAddress:     "127.0.0.1:2002",
			PLCAddress:         "127.0.0.1:502",
			SensorAddress:      8256, // Значение по умолчанию
			RejectorAddress:    8194, // Значение по умолчанию
			GreenLampAddress:   8193, // Значение по умолчанию
			RedLampAddress:     8194, // Значение по умолчанию
			ScanDelay:          45,
			RejectorDelay:      10,
			RejectionDuration:  100,
			CodeLength:         37, // Длина кода DataMatrix по умолчанию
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
