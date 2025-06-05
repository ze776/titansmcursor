// internal/service/files.go
package service

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ezline/internal/logger"
	"ezline/internal/models"
)

// MarkFile представляет структуру входного XML файла
type MarkFile struct {
	XMLName     xml.Name `xml:"root"`
	DocumentID  string   `xml:"document_id"`
	LineID      string   `xml:"line_id"`
	GTIN        string   `xml:"gtin"`
	GTINName    string   `xml:"gtin_N"`
	Date        string   `xml:"data"`
	BatchNumber string   `xml:"batch"`
	Labels      struct {
		Label []string `xml:"label"`
	} `xml:"labels"`
}

// SerializationFile представляет структуру выходного XML файла
type SerializationFile struct {
	XMLName              xml.Name `xml:"Document"`
	DocumentID           string   `xml:"document_id"`
	LineID               string   `xml:"line_id"`
	GTIN                 string   `xml:"gtin"`
	Date                 string   `xml:"data"`
	BatchNumber          string   `xml:"batch"`
	SerializationContent struct {
		CIS []struct {
			Value string `xml:",cdata"`
		} `xml:"cis"`
	} `xml:"serialization_content"`
}

// FileManager обрабатывает операции с файлами
type FileManager struct {
	incomingDir  string
	outgoingDir  string
	archiveDir   string
	configLineID string
	logger       logger.Logger
}

func NewFileManager(incomingDir, outgoingDir, archiveDir, configLineID string, logger logger.Logger) *FileManager {
	return &FileManager{
		incomingDir:  incomingDir,
		outgoingDir:  outgoingDir,
		archiveDir:   archiveDir,
		configLineID: configLineID,
		logger:       logger,
	}
}

// ListMarkFiles возвращает список доступных файлов для обработки
func (m *FileManager) ListMarkFiles() ([]string, error) {
	pattern := filepath.Join(m.incomingDir, "OUT_MARK_*.xml")
	return filepath.Glob(pattern)
}

// ParseMarkFile разбирает файл OUT_MARK_*.xml и создает задание и коды
func (m *FileManager) ParseMarkFile(filePath string) (*models.Task, []*models.Code, error) {
	// Читаем файл
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, nil, fmt.Errorf("не удалось прочитать файл %s: %w", filePath, err)
	}

	// Логируем попытку парсинга и часть содержимого
	// Определяем минимальную длину для безопасного среза
	logDataLen := 512
	if len(data) < logDataLen {
		logDataLen = len(data)
	}
	m.logger.Debugf("Попытка парсинга XML файла: %s, Содержимое (первые %d байт): %s", filePath, logDataLen, string(data[:logDataLen]))

	// Разбираем XML
	var markFile MarkFile
	if err := xml.Unmarshal(data, &markFile); err != nil {
		m.logger.Errorf("Ошибка анмаршалинга XML из файла %s: %v", filePath, err)
		return nil, nil, fmt.Errorf("ошибка разбора XML файла %s: %w", filePath, err)
	}

	// ПРОВЕРКА на пустой DocumentID
	if strings.TrimSpace(markFile.DocumentID) == "" {
		m.logger.Errorf("Ошибка в XML файле %s: document_id отсутствует или пуст.", filePath)
		return nil, nil, fmt.Errorf("document_id отсутствует или пуст в файле %s", filePath)
	}

	// ПРОВЕРКА на пустой GTIN (добавим по аналогии, т.к. это тоже важное поле)
	if strings.TrimSpace(markFile.GTIN) == "" {
		m.logger.Errorf("Ошибка в XML файле %s: gtin отсутствует или пуст.", filePath)
		return nil, nil, fmt.Errorf("gtin отсутствует или пуст в файле %s", filePath)
	}

	// ПРОВЕРКА на соответствие line_id
	if strings.TrimSpace(markFile.LineID) != "" && strings.TrimSpace(markFile.LineID) != m.configLineID {
		m.logger.Errorf("Ошибка в XML файле %s: line_id (%s) не соответствует конфигурации (%s).", filePath, markFile.LineID, m.configLineID)
		return nil, nil, fmt.Errorf("line_id (%s) не соответствует линии (%s) в файле %s", markFile.LineID, m.configLineID, filePath)
	}

	// Создаем модель задания
	task := models.NewTaskFromFile(
		markFile.DocumentID,
		markFile.GTIN,
		markFile.GTINName,
		markFile.Date,
		markFile.BatchNumber,
		len(markFile.Labels.Label),
	)

	// Создаем коды
	codes := make([]*models.Code, 0, len(markFile.Labels.Label))
	for _, label := range markFile.Labels.Label {
		code := models.NewCode(label, markFile.DocumentID)
		codes = append(codes, code)
	}

	return task, codes, nil
}

// GenerateSerializationFile создает файл OUT_SERIALIZATION_*.xml
func (m *FileManager) GenerateSerializationFile(task *models.Task, codes []*models.Code) (string, error) {
	// Создаем структуру файла
	outFile := SerializationFile{
		DocumentID:  task.ID,
		LineID:      m.configLineID,
		GTIN:        task.GTIN,
		Date:        task.Date,
		BatchNumber: task.BatchNumber,
	}

	// Добавляем отсканированные коды
	for _, code := range codes {
		if code.Status == models.CodeStatusScanned {
			cis := struct {
				Value string `xml:",cdata"`
			}{Value: code.Value}
			outFile.SerializationContent.CIS = append(outFile.SerializationContent.CIS, cis)
		}
	}

	// Сериализуем в XML
	output, err := xml.MarshalIndent(outFile, "", "  ")
	if err != nil {
		return "", err
	}

	// Добавляем XML-заголовок
	output = append([]byte(xml.Header), output...)

	// Создаем имя файла
	outPath := filepath.Join(m.outgoingDir, "OUT_SERIALIZATION_"+task.ID+".xml")

	// Записываем файл
	if err := os.WriteFile(outPath, output, 0644); err != nil {
		return "", err
	}

	return outPath, nil
}

// Добавляем функцию для архивации файла
func (m *FileManager) ArchiveFile(filePath string) (string, error) {
	// Получаем имя файла без пути
	fileName := filepath.Base(filePath)

	// Создаем путь к файлу в архивной директории
	archivePath := filepath.Join(m.archiveDir, fileName)

	// Если файл с таким именем уже существует, добавляем временную метку
	if _, err := os.Stat(archivePath); err == nil {
		ext := filepath.Ext(fileName)
		baseName := fileName[:len(fileName)-len(ext)]
		timestamp := time.Now().Format("20060102-150405")
		archivePath = filepath.Join(m.archiveDir, baseName+"_"+timestamp+ext)
	}

	m.logger.Infof("Архивирую файл %s -> %s", filePath, archivePath)

	// Читаем исходный файл
	data, err := os.ReadFile(filePath)
	if err != nil {
		return "", fmt.Errorf("ошибка чтения файла %s для архивации: %w", filePath, err)
	}

	// Записываем в архив
	if err := os.WriteFile(archivePath, data, 0644); err != nil {
		return "", fmt.Errorf("ошибка записи в архив %s: %w", archivePath, err)
	}

	// Удаляем исходный файл
	if err := os.Remove(filePath); err != nil {
		// Попытаемся вернуть файл из архива, если удаление не удалось, чтобы избежать потери данных
		// Это очень простая попытка отката.
		m.logger.Errorf("Ошибка удаления исходного файла %s после архивации: %v. Попытка восстановить из архива.", filePath, err)
		if errRecover := os.Rename(archivePath, filePath); errRecover != nil {
			m.logger.Errorf("КРИТИЧЕСКАЯ ОШИБКА: не удалось удалить исходный файл %s И не удалось восстановить его из архива %s: %v", filePath, archivePath, errRecover)
		} else {
			m.logger.Infof("Исходный файл %s был восстановлен из архива %s после неудачного удаления.", filePath, archivePath)
		}
		return "", fmt.Errorf("ошибка удаления исходного файла %s: %w", filePath, err)
	}

	m.logger.Infof("Файл успешно перемещен в архив: %s", archivePath)
	return archivePath, nil
}
