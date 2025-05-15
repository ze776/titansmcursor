// internal/service/files.go
package service

import (
	"encoding/xml"
	"filemarker/internal/models"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"
)

// MarkFile представляет структуру входного XML файла
type MarkFile struct {
	XMLName     xml.Name `xml:"root"`
	DocumentID  string   `xml:"document_id"`
	GTIN        string   `xml:"gtin"`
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
	GTIN                 string   `xml:"gitin"`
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
	incomingDir string
	outgoingDir string
	archiveDir  string
}

func NewFileManager(incomingDir, outgoingDir, archiveDir string) *FileManager {
	return &FileManager{
		incomingDir: incomingDir,
		outgoingDir: outgoingDir,
		archiveDir:  archiveDir,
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
		return nil, nil, err
	}

	// Разбираем XML
	var markFile MarkFile
	if err := xml.Unmarshal(data, &markFile); err != nil {
		return nil, nil, err
	}

	// Создаем модель задания
	task := models.NewTask(
		markFile.DocumentID,
		markFile.GTIN,
		markFile.Date,
		markFile.BatchNumber,
		len(markFile.Labels.Label),
		filePath,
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

	log.Printf("Архивирую файл %s -> %s", filePath, archivePath)

	// Читаем исходный файл
	data, err := os.ReadFile(filePath)
	if err != nil {
		return "", fmt.Errorf("ошибка чтения файла: %w", err)
	}

	// Записываем в архив
	if err := os.WriteFile(archivePath, data, 0644); err != nil {
		return "", fmt.Errorf("ошибка записи в архив: %w", err)
	}

	// Удаляем исходный файл
	if err := os.Remove(filePath); err != nil {
		return "", fmt.Errorf("ошибка удаления исходного файла: %w", err)
	}

	log.Printf("Файл успешно перемещен в архив: %s", archivePath)
	return archivePath, nil
}
