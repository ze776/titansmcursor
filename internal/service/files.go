// internal/service/files.go
package service

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ezline/internal/db"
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

// AggregationLvl1File структура для файла OUT_AGGREGATION_LVL1_*.xml
type AggregationLvl1File struct {
	XMLName          xml.Name `xml:"Document"`
	DocumentID       string   `xml:"document_id"`
	LineID           string   `xml:"line_id"`
	GTIN             string   `xml:"gtin"`
	Data             string   `xml:"data"`
	Batch            string   `xml:"batch"`
	ManufacturerName string   `xml:"manufacturer_name"`
	ManufacturerINN  string   `xml:"manufacturer_inn"`

	PackContents []struct {
		PackCode struct {
			Value string `xml:",cdata"`
		} `xml:"pack_code"`
		CIS []struct {
			Value string `xml:",cdata"`
		} `xml:"cis"`
	} `xml:"pack_content"`
}

// AggregationLvl2File структура для файла OUT_AGGREGATION_LVL2_*.xml
type AggregationLvl2File struct {
	XMLName          xml.Name `xml:"Document"`
	DocumentID       string   `xml:"document_id"`
	LineID           string   `xml:"line_id"`
	GTIN             string   `xml:"gtin"`
	Data             string   `xml:"data"`
	Batch            string   `xml:"batch"`
	ManufacturerName string   `xml:"manufacturer_name"`
	ManufacturerINN  string   `xml:"manufacturer_inn"`

	PackContents []struct {
		PackCode struct {
			Value string `xml:",cdata"`
		} `xml:"pack_code"`
		CIS []struct {
			Value string `xml:",cdata"`
		} `xml:"cis"`
	} `xml:"pack_content"`
}

// FileManager обрабатывает операции с файлами
type FileManager struct {
	incomingDir  string
	outgoingDir  string
	archiveDir   string
	configLineID string
	logger       logger.Logger
	validator    *AggregationValidator // Добавляем валидатор агрегации
}

func NewFileManager(incomingDir, outgoingDir, archiveDir, configLineID string, logger logger.Logger) *FileManager {
	return &FileManager{
		incomingDir:  incomingDir,
		outgoingDir:  outgoingDir,
		archiveDir:   archiveDir,
		configLineID: configLineID,
		logger:       logger,
		validator:    NewAggregationValidator(), // Инициализируем валидатор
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

// ArchiveFile перемещает файл в архивную директорию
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

// ============ МЕТОДЫ ДЛЯ РАБОТЫ С ФАЙЛАМИ АГРЕГАЦИИ ============

// ListAggregationFiles возвращает список доступных файлов агрегации для обработки
func (m *FileManager) ListAggregationFiles() ([]string, error) {
	pattern := filepath.Join(m.incomingDir, "IN_AGGREGATION_*.xml")
	files, err := filepath.Glob(pattern)
	if err != nil {
		m.logger.Errorf("Ошибка поиска файлов агрегации по шаблону %s: %v", pattern, err)
		return nil, fmt.Errorf("ошибка поиска файлов агрегации: %w", err)
	}

	m.logger.Debugf("Найдено файлов агрегации: %d", len(files))
	return files, nil
}

// GetFileMetadata извлекает метаданные файла агрегации для отображения в интерфейсе
func (m *FileManager) GetFileMetadata(filePath string) (*models.FileMetadata, error) {
	// Получаем информацию о файле
	fileInfo, err := os.Stat(filePath)
	if err != nil {
		m.logger.Errorf("Ошибка получения информации о файле %s: %v", filePath, err)
		return nil, fmt.Errorf("ошибка получения информации о файле: %w", err)
	}

	// Читаем и парсим XML файл
	data, err := os.ReadFile(filePath)
	if err != nil {
		m.logger.Errorf("Ошибка чтения файла %s: %v", filePath, err)
		return nil, fmt.Errorf("ошибка чтения файла: %w", err)
	}

	var aggregationFile models.AggregationFile
	if err := xml.Unmarshal(data, &aggregationFile); err != nil {
		m.logger.Errorf("Ошибка парсинга XML файла %s: %v", filePath, err)
		return nil, fmt.Errorf("ошибка парсинга XML файла: %w", err)
	}

	// Создаем метаданные
	metadata := &models.FileMetadata{
		FileName:   filepath.Base(filePath),
		FilePath:   filePath,
		DocumentID: aggregationFile.DocumentID,
		GTIN:       aggregationFile.GTIN,
		GTINName:   aggregationFile.GTINName,
		Level:      aggregationFile.AggregationSettings.Level,
		Mode:       aggregationFile.AggregationSettings.Mode,
		L00Count:   aggregationFile.CodeDivision.L00All,
		L01Count:   aggregationFile.CodeDivision.L01All,
		L02Count:   aggregationFile.CodeDivision.L02All,
		ModTime:    fileInfo.ModTime(),
	}

	return metadata, nil
}

// ListAggregationFilesWithMetadata возвращает список файлов агрегации с метаданными
func (m *FileManager) ListAggregationFilesWithMetadata() ([]*models.FileMetadata, error) {
	// Получаем список файлов
	files, err := m.ListAggregationFiles()
	if err != nil {
		return nil, err
	}

	// Извлекаем метаданные для каждого файла
	var metadataList []*models.FileMetadata
	for _, filePath := range files {
		metadata, err := m.GetFileMetadata(filePath)
		if err != nil {
			m.logger.Errorf("Ошибка получения метаданных файла %s: %v", filePath, err)
			// Пропускаем файлы с ошибками, но продолжаем обработку остальных
			continue
		}
		metadataList = append(metadataList, metadata)
	}

	return metadataList, nil
}

// ParseAggregationFile разбирает файл IN_AGGREGATION_*.xml, валидирует его и создает задание агрегации
func (m *FileManager) ParseAggregationFile(filePath string) (*models.AggregationTask, []*models.AggregationCode, error) {
	m.logger.Infof("Начинаю парсинг файла агрегации: %s", filePath)

	// Читаем файл
	data, err := os.ReadFile(filePath)
	if err != nil {
		m.logger.Errorf("Не удалось прочитать файл агрегации %s: %v", filePath, err)
		return nil, nil, fmt.Errorf("не удалось прочитать файл %s: %w", filePath, err)
	}

	// Логируем информацию о файле
	logDataLen := 512
	if len(data) < logDataLen {
		logDataLen = len(data)
	}
	m.logger.Debugf("Размер файла агрегации: %d байт, Содержимое (первые %d байт): %s",
		len(data), logDataLen, string(data[:logDataLen]))

	// Разбираем XML
	var aggregationFile models.AggregationFile
	if err := xml.Unmarshal(data, &aggregationFile); err != nil {
		m.logger.Errorf("Ошибка анмаршалинга XML из файла агрегации %s: %v", filePath, err)
		return nil, nil, fmt.Errorf("ошибка разбора XML файла %s: %w", filePath, err)
	}

	m.logger.Infof("XML файл агрегации успешно загружен. DocumentID: %s, GTIN: %s",
		aggregationFile.DocumentID, aggregationFile.GTIN)

	// ВАЛИДАЦИЯ файла агрегации
	if err := m.validator.ValidateForProcessing(&aggregationFile); err != nil {
		m.logger.Errorf("Ошибка валидации файла агрегации %s: %v", filePath, err)
		return nil, nil, fmt.Errorf("файл агрегации не прошел валидацию: %w", err)
	}

	m.logger.Infof("Файл агрегации прошел валидацию успешно")

	// ПРОВЕРКА на соответствие line_id (аналогично ParseMarkFile)
	if strings.TrimSpace(aggregationFile.LineID) != "" &&
		strings.TrimSpace(aggregationFile.LineID) != m.configLineID {
		m.logger.Errorf("Ошибка в файле агрегации %s: line_id (%s) не соответствует конфигурации (%s).",
			filePath, aggregationFile.LineID, m.configLineID)
		return nil, nil, fmt.Errorf("line_id (%s) не соответствует линии (%s) в файле %s",
			aggregationFile.LineID, m.configLineID, filePath)
	}

	// Создаем задачу агрегации
	task := models.NewAggregationTask(&aggregationFile)
	m.logger.Infof("Создана задача агрегации: ID=%s, Режим=%s, Уровень=%s",
		task.ID, task.Mode, task.Level)

	// Создаем коды агрегации
	codes, err := m.createAggregationCodes(task.ID, &aggregationFile)
	if err != nil {
		m.logger.Errorf("Ошибка создания кодов агрегации для задачи %s: %v", task.ID, err)
		return nil, nil, fmt.Errorf("ошибка создания кодов агрегации: %w", err)
	}

	m.logger.Infof("Файл агрегации успешно обработан. Создано кодов: L00=%d, L01=%d, L02=%d",
		len(m.filterCodesByLevel(codes, models.CodeLevelL00)),
		len(m.filterCodesByLevel(codes, models.CodeLevelL01)),
		len(m.filterCodesByLevel(codes, models.CodeLevelL02)))

	return task, codes, nil
}

// createAggregationCodes создает коды агрегации из файла
func (m *FileManager) createAggregationCodes(taskID string, af *models.AggregationFile) ([]*models.AggregationCode, error) {
	var codes []*models.AggregationCode

	// Создаем коды L00 (индивидуальные) - только для режима predefined
	if af.IsPredefinedMode() {
		l00Codes := af.GetL00Codes()
		for _, code := range l00Codes {
			if strings.TrimSpace(code) != "" {
				aggregationCode := models.NewAggregationCode(taskID, code, models.CodeLevelL00)
				codes = append(codes, aggregationCode)
			}
		}
		m.logger.Debugf("Создано кодов L00: %d", len(l00Codes))
	}

	// Создаем коды L01 (коробки) - всегда обязательны
	l01Codes := af.GetL01Codes()
	for _, code := range l01Codes {
		if strings.TrimSpace(code) != "" {
			aggregationCode := models.NewAggregationCode(taskID, code, models.CodeLevelL01)
			codes = append(codes, aggregationCode)
		}
	}
	m.logger.Debugf("Создано кодов L01: %d", len(l01Codes))

	// Создаем коды L02 (паллеты) - только для полной агрегации
	if af.IsFullAggregation() {
		l02Codes := af.GetL02Codes()
		for _, code := range l02Codes {
			if strings.TrimSpace(code) != "" {
				aggregationCode := models.NewAggregationCode(taskID, code, models.CodeLevelL02)
				codes = append(codes, aggregationCode)
			}
		}
		m.logger.Debugf("Создано кодов L02: %d", len(l02Codes))
	}

	return codes, nil
}

// filterCodesByLevel фильтрует коды по уровню (вспомогательная функция)
func (m *FileManager) filterCodesByLevel(codes []*models.AggregationCode, level string) []*models.AggregationCode {
	var filtered []*models.AggregationCode
	for _, code := range codes {
		if code.Level == level {
			filtered = append(filtered, code)
		}
	}
	return filtered
}

// GenerateAggregationLvl1File создает файл первого уровня агрегации OUT_AGGREGATION_LVL1_*.xml
func (m *FileManager) GenerateAggregationLvl1File(task *models.AggregationTask, l01Aggregates map[string][]string) (string, error) {
	m.logger.Infof("Генерирую файл результата агрегации L01 для задачи: %s", task.ID)

	// Создаем структуру файла согласно документации
	lvl1File := AggregationLvl1File{
		DocumentID:       task.DocumentID,
		LineID:           task.LineID,
		GTIN:             task.GTIN,
		Data:             task.Data,
		Batch:            task.Batch,
		ManufacturerName: task.ManufacturerName,
		ManufacturerINN:  task.ManufacturerINN,
	}

	// Заполняем агрегаты L01 (коробки с товарами)
	for l01Code, l00Codes := range l01Aggregates {
		packContent := struct {
			PackCode struct {
				Value string `xml:",cdata"`
			} `xml:"pack_code"`
			CIS []struct {
				Value string `xml:",cdata"`
			} `xml:"cis"`
		}{
			PackCode: struct {
				Value string `xml:",cdata"`
			}{Value: l01Code},
		}

		// Добавляем индивидуальные коды (L00) в коробку
		for _, l00Code := range l00Codes {
			cis := struct {
				Value string `xml:",cdata"`
			}{Value: l00Code}
			packContent.CIS = append(packContent.CIS, cis)
		}

		lvl1File.PackContents = append(lvl1File.PackContents, packContent)
	}

	// Сериализуем в XML
	output, err := xml.MarshalIndent(lvl1File, "", "  ")
	if err != nil {
		m.logger.Errorf("Ошибка сериализации XML файла L01: %v", err)
		return "", fmt.Errorf("ошибка сериализации XML: %w", err)
	}

	// Добавляем XML-заголовок
	output = append([]byte(xml.Header), output...)

	// Создаем имя файла
	outPath := filepath.Join(m.outgoingDir, "OUT_AGGREGATION_LVL1_"+task.DocumentID+".xml")

	// Записываем файл
	if err := os.WriteFile(outPath, output, 0644); err != nil {
		m.logger.Errorf("Ошибка записи файла L01 %s: %v", outPath, err)
		return "", fmt.Errorf("ошибка записи файла: %w", err)
	}

	m.logger.Infof("Файл результата агрегации L01 создан: %s", outPath)
	return outPath, nil
}

// GenerateAggregationLvl2File создает файл второго уровня агрегации OUT_AGGREGATION_LVL2_*.xml
func (m *FileManager) GenerateAggregationLvl2File(task *models.AggregationTask, l02Aggregates map[string][]string) (string, error) {
	m.logger.Infof("Генерирую файл результата агрегации L02 для задачи: %s", task.ID)

	// Создаем структуру файла согласно документации
	lvl2File := AggregationLvl2File{
		DocumentID:       task.DocumentID,
		LineID:           task.LineID,
		GTIN:             task.GTIN,
		Data:             task.Data,
		Batch:            task.Batch,
		ManufacturerName: task.ManufacturerName,
		ManufacturerINN:  task.ManufacturerINN,
	}

	// Заполняем агрегаты L02 (паллеты с коробками)
	for l02Code, l01Codes := range l02Aggregates {
		packContent := struct {
			PackCode struct {
				Value string `xml:",cdata"`
			} `xml:"pack_code"`
			CIS []struct {
				Value string `xml:",cdata"`
			} `xml:"cis"`
		}{
			PackCode: struct {
				Value string `xml:",cdata"`
			}{Value: l02Code},
		}

		// Добавляем коды коробок (L01) в паллету
		for _, l01Code := range l01Codes {
			cis := struct {
				Value string `xml:",cdata"`
			}{Value: l01Code}
			packContent.CIS = append(packContent.CIS, cis)
		}

		lvl2File.PackContents = append(lvl2File.PackContents, packContent)
	}

	// Сериализуем в XML
	output, err := xml.MarshalIndent(lvl2File, "", "  ")
	if err != nil {
		m.logger.Errorf("Ошибка сериализации XML файла L02: %v", err)
		return "", fmt.Errorf("ошибка сериализации XML: %w", err)
	}

	// Добавляем XML-заголовок
	output = append([]byte(xml.Header), output...)

	// Создаем имя файла
	outPath := filepath.Join(m.outgoingDir, "OUT_AGGREGATION_LVL2_"+task.DocumentID+".xml")

	// Записываем файл
	if err := os.WriteFile(outPath, output, 0644); err != nil {
		m.logger.Errorf("Ошибка записи файла L02 %s: %v", outPath, err)
		return "", fmt.Errorf("ошибка записи файла: %w", err)
	}

	m.logger.Infof("Файл результата агрегации L02 создан: %s", outPath)
	return outPath, nil
}

// GenerateAggregationResultFiles создает все необходимые файлы результатов агрегации
func (m *FileManager) GenerateAggregationResultFiles(task *models.AggregationTask, l01Aggregates, l02Aggregates map[string][]string) ([]string, error) {
	var resultPaths []string

	// Создаем файл L01 (всегда нужен)
	if len(l01Aggregates) > 0 {
		lvl1Path, err := m.GenerateAggregationLvl1File(task, l01Aggregates)
		if err != nil {
			return nil, fmt.Errorf("ошибка создания файла L01: %w", err)
		}
		resultPaths = append(resultPaths, lvl1Path)
	}

	// Создаем файл L02 (только для полной агрегации)
	if task.Level == models.AggregationLevelFull && len(l02Aggregates) > 0 {
		lvl2Path, err := m.GenerateAggregationLvl2File(task, l02Aggregates)
		if err != nil {
			return nil, fmt.Errorf("ошибка создания файла L02: %w", err)
		}
		resultPaths = append(resultPaths, lvl2Path)
	}

	m.logger.Infof("Создано файлов результатов агрегации: %d", len(resultPaths))
	return resultPaths, nil
}

// ProcessAggregationFileToDatabase обрабатывает файл агрегации и сохраняет его в БД
// Возвращает ID задачи, количество сохраненных кодов и ошибку
func (m *FileManager) ProcessAggregationFileToDatabase(filePath string, database *db.Database) (taskID string, codesCount int, err error) {
	m.logger.Infof("Начинаю обработку файла агрегации: %s", filePath)

	// 1. Парсим файл агрегации
	task, codes, err := m.ParseAggregationFile(filePath)
	if err != nil {
		m.logger.Errorf("Ошибка парсинга файла агрегации %s: %v", filePath, err)
		return "", 0, fmt.Errorf("ошибка парсинга файла: %w", err)
	}

	m.logger.Infof("Файл успешно разобран. Задача: %s, кодов: %d", task.ID, len(codes))

	// 2. Сохраняем задачу агрегации в БД
	if err := database.SaveAggregationTask(task); err != nil {
		m.logger.Errorf("Ошибка сохранения задачи агрегации %s: %v", task.ID, err)
		return "", 0, fmt.Errorf("ошибка сохранения задачи: %w", err)
	}

	m.logger.Infof("Задача агрегации сохранена в БД: %s", task.ID)

	// 3. Сохраняем коды агрегации в БД
	if len(codes) > 0 {
		if err := database.SaveAggregationCodes(codes); err != nil {
			m.logger.Errorf("Ошибка сохранения кодов агрегации для задачи %s: %v", task.ID, err)
			return "", 0, fmt.Errorf("ошибка сохранения кодов: %w", err)
		}
		m.logger.Infof("Коды агрегации сохранены в БД: %d шт.", len(codes))
	}

	// 4. Архивируем файл
	archivePath, err := m.ArchiveFile(filePath)
	if err != nil {
		m.logger.Errorf("Ошибка архивирования файла %s: %v", filePath, err)
		// Не возвращаем ошибку, так как основная работа выполнена
		m.logger.Warnf("Файл не был заархивирован, но данные сохранены в БД")
	} else {
		m.logger.Infof("Файл заархивирован: %s -> %s", filePath, archivePath)
	}

	m.logger.Infof("Обработка файла агрегации завершена успешно. Задача: %s, кодов: %d", task.ID, len(codes))
	return task.ID, len(codes), nil
}

// GenerateAggregationL01OutputFile генерирует выходной файл агрегации L01 из базы данных
func (m *FileManager) GenerateAggregationL01OutputFile(database *db.Database, taskID string) (string, error) {
	m.logger.Infof("Генерирую выходной файл агрегации L01 для задачи: %s", taskID)

	// 1. Получаем задачу агрегации
	task, err := database.GetAggregationTaskByID(taskID)
	if err != nil {
		return "", fmt.Errorf("ошибка получения задачи: %v", err)
	}

	// 2. Получаем все коды агрегации для задачи
	allCodes, err := database.GetAggregationCodesByTaskID(taskID)
	if err != nil {
		return "", fmt.Errorf("ошибка получения кодов: %v", err)
	}

	// 3. Группируем коды по уровням
	l00Codes := make(map[int][]string) // map[parentL01ID][]l00Codes
	l01Codes := make(map[int]string)   // map[l01ID]l01Code

	for _, code := range allCodes {
		switch code.Level {
		case "l_00":
			if code.ParentCodeID != nil {
				l00Codes[*code.ParentCodeID] = append(l00Codes[*code.ParentCodeID], code.Code)
			}
		case "l_01":
			if code.Status == "used" {
				l01Codes[code.ID] = code.Code
			}
		}
	}

	// 4. Создаем структуру для генерации файла
	l01Aggregates := make(map[string][]string)
	for l01ID, l01Code := range l01Codes {
		if l00CodesForL01, exists := l00Codes[l01ID]; exists {
			l01Aggregates[l01Code] = l00CodesForL01
		}
	}

	m.logger.Infof("Найдено агрегатов L01: %d", len(l01Aggregates))
	for l01Code, l00List := range l01Aggregates {
		m.logger.Debugf("L01 %s: %d кодов L00", l01Code, len(l00List))
	}

	// 5. Генерируем файл
	if len(l01Aggregates) > 0 {
		outputPath, err := m.GenerateAggregationLvl1File(task, l01Aggregates)
		if err != nil {
			return "", fmt.Errorf("ошибка генерации файла L01: %v", err)
		}
		m.logger.Infof("Выходной файл L01 создан: %s", outputPath)
		return outputPath, nil
	} else {
		m.logger.Warn("Нет данных для генерации файла L01 (агрегаты L01 не найдены)")
		return "", fmt.Errorf("нет данных для генерации файла L01")
	}
}

// GenerateAggregationL02OutputFile генерирует выходной файл агрегации L02 из базы данных
func (m *FileManager) GenerateAggregationL02OutputFile(database *db.Database, taskID string) (string, error) {
	m.logger.Infof("Генерирую выходной файл агрегации L02 для задачи: %s", taskID)

	// 1. Получаем задачу агрегации
	task, err := database.GetAggregationTaskByID(taskID)
	if err != nil {
		return "", fmt.Errorf("ошибка получения задачи: %v", err)
	}

	// 2. Получаем все коды агрегации для задачи
	allCodes, err := database.GetAggregationCodesByTaskID(taskID)
	if err != nil {
		return "", fmt.Errorf("ошибка получения кодов: %v", err)
	}

	// 3. Группируем коды по уровням для L02
	l01Codes := make(map[int][]string) // map[parentL02ID][]l01Codes
	l02Codes := make(map[int]string)   // map[l02ID]l02Code

	for _, code := range allCodes {
		switch code.Level {
		case "l_01":
			if code.Status == "used" && code.ParentCodeID != nil {
				l01Codes[*code.ParentCodeID] = append(l01Codes[*code.ParentCodeID], code.Code)
			}
		case "l_02":
			if code.Status == "used" {
				l02Codes[code.ID] = code.Code
			}
		}
	}

	// 4. Создаем структуру для генерации файла L02
	l02Aggregates := make(map[string][]string)
	for l02ID, l02Code := range l02Codes {
		if l01CodesForL02, exists := l01Codes[l02ID]; exists {
			l02Aggregates[l02Code] = l01CodesForL02
		}
	}

	m.logger.Infof("Найдено агрегатов L02: %d", len(l02Aggregates))
	for l02Code, l01List := range l02Aggregates {
		m.logger.Debugf("L02 %s: %d кодов L01", l02Code, len(l01List))
	}

	// 5. Генерируем файл L02
	if len(l02Aggregates) > 0 {
		outputPath, err := m.GenerateAggregationLvl2File(task, l02Aggregates)
		if err != nil {
			return "", fmt.Errorf("ошибка генерации файла L02: %v", err)
		}
		m.logger.Infof("Выходной файл L02 создан: %s", outputPath)
		return outputPath, nil
	} else {
		m.logger.Warn("Нет данных для генерации файла L02 (агрегаты L02 не найдены)")
		return "", fmt.Errorf("нет данных для генерации файла L02")
	}
}
