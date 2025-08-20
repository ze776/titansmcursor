// internal/db/sqlite.go
package db

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"ezline/internal/models"

	_ "github.com/mattn/go-sqlite3"
)

// Database представляет подключение к базе данных
type Database struct {
	db *sql.DB
}

// Connect устанавливает соединение с базой данных
func Connect(dbPath string) (*Database, error) {
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, err
	}

	if err := db.Ping(); err != nil {
		return nil, err
	}

	database := &Database{db: db}
	if err := database.createTables(); err != nil {
		return nil, err
	}

	return database, nil
}

// Close закрывает соединение с базой данных
func (d *Database) Close() error {
	return d.db.Close()
}

// createTables создает необходимые таблицы, если они не существуют
func (d *Database) createTables() error {
	// Таблица заданий
	_, err := d.db.Exec(`
	CREATE TABLE IF NOT EXISTS tasks (
		id TEXT PRIMARY KEY,
		gtin TEXT NOT NULL,
		gtin_name TEXT,
		date TEXT NOT NULL,
		batch_number TEXT NOT NULL,
		total_codes INTEGER NOT NULL,
		source_type TEXT NOT NULL DEFAULT 'file',
		status TEXT NOT NULL,
		created_at TIMESTAMP NOT NULL,
		started_at TIMESTAMP,
		completed_at TIMESTAMP,
		scanned_codes INTEGER DEFAULT 0,
		rejected_codes INTEGER DEFAULT 0
	)`)
	if err != nil {
		return err
	}

	// Таблица кодов
	_, err = d.db.Exec(`
	CREATE TABLE IF NOT EXISTS codes (
		value TEXT NOT NULL,
		task_id TEXT NOT NULL,
		status TEXT NOT NULL,
		scanned_at TIMESTAMP,
		PRIMARY KEY (value, task_id),
		FOREIGN KEY (task_id) REFERENCES tasks(id)
	)`)
	if err != nil {
		return err
	}

	// Таблица активного задания
	_, err = d.db.Exec(`
	CREATE TABLE IF NOT EXISTS active_task (
		task_id TEXT PRIMARY KEY,
		FOREIGN KEY (task_id) REFERENCES tasks(id)
	)`)
	if err != nil {
		return err
	}

	// Таблица активной задачи агрегации
	_, err = d.db.Exec(`
	CREATE TABLE IF NOT EXISTS active_aggregation_task (
		task_id TEXT PRIMARY KEY,
		FOREIGN KEY (task_id) REFERENCES aggregation_tasks(id)
	)`)
	if err != nil {
		return err
	}

	// Таблица настроек
	_, err = d.db.Exec(`
	CREATE TABLE IF NOT EXISTS settings (
		id INTEGER PRIMARY KEY,
		delay_before_reject INTEGER NOT NULL,
		reject_duration INTEGER NOT NULL,
		scan_interval INTEGER NOT NULL,
		updated_at TIMESTAMP NOT NULL
	)`)
	if err != nil {
		return err
	}

	// Таблица задач агрегации
	_, err = d.db.Exec(`
	CREATE TABLE IF NOT EXISTS aggregation_tasks (
		id TEXT PRIMARY KEY,
		document_id TEXT NOT NULL,
		status TEXT NOT NULL,
		division TEXT,
		destination_n TEXT,
		manufacturer_name TEXT,
		manufacturer_inn TEXT,
		data TEXT,
		batch TEXT,
                gtin_name TEXT,
                gtin TEXT,
                gtin_group TEXT,
                line_id TEXT,
		level TEXT,
		l01_template TEXT,
		mode TEXT,
		l_00_all INTEGER DEFAULT 0,
		l_01_all INTEGER DEFAULT 0,
		l_02_all INTEGER DEFAULT 0,
		l_00_per_01 INTEGER DEFAULT 0,
		l_01_per_02 INTEGER DEFAULT 0,
		l_00_processed INTEGER DEFAULT 0,
		l_01_created INTEGER DEFAULT 0,
		l_02_created INTEGER DEFAULT 0,
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		started_at TIMESTAMP,
		finished_at TIMESTAMP
	)`)
	if err != nil {
		return err
	}

	// Таблица кодов агрегации
	_, err = d.db.Exec(`
	CREATE TABLE IF NOT EXISTS aggregation_codes (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		task_id TEXT NOT NULL,
		code TEXT NOT NULL,
		level TEXT NOT NULL,
		status TEXT NOT NULL,
		parent_code_id INTEGER,
		created_at TIMESTAMP NOT NULL,
		used_at TIMESTAMP,
		FOREIGN KEY (task_id) REFERENCES aggregation_tasks(id),
		FOREIGN KEY (parent_code_id) REFERENCES aggregation_codes(id)
	)`)
	if err != nil {
		return err
	}

	// Индекс для быстрого поиска кодов по задаче
	_, err = d.db.Exec(`
	CREATE INDEX IF NOT EXISTS idx_aggregation_codes_task_id 
	ON aggregation_codes(task_id)`)
	if err != nil {
		return err
	}

	// Индекс для быстрого поиска кодов по уровню и статусу
	_, err = d.db.Exec(`
	CREATE INDEX IF NOT EXISTS idx_aggregation_codes_level_status 
	ON aggregation_codes(task_id, level, status)`)
	if err != nil {
		return err
	}

	// Вставляем настройки по умолчанию, если таблица пустая
	var count int
	err = d.db.QueryRow("SELECT COUNT(*) FROM settings").Scan(&count)
	if err != nil {
		return err
	}

	if count == 0 {
		_, err = d.db.Exec(`
		INSERT INTO settings (delay_before_reject, reject_duration, scan_interval, updated_at)
		VALUES (?, ?, ?, ?)`,
			models.DefaultDelayBeforeReject,
			models.DefaultRejectDuration,
			models.DefaultScanInterval,
			time.Now())
		if err != nil {
			return err
		}
	}

	return nil
}

// SaveTask сохраняет задание в базе данных
func (d *Database) SaveTask(task *models.Task) error {
	_, err := d.db.Exec(`
    INSERT INTO tasks (
        id, gtin, gtin_name, date, batch_number, total_codes, source_type, 
        status, created_at, started_at, completed_at, 
        scanned_codes, rejected_codes
    ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		task.ID, task.GTIN, task.GTINName, task.Date, task.BatchNumber, task.TotalCodes,
		task.SourceType, task.Status, task.CreatedAt, task.StartedAt,
		task.CompletedAt, task.ScannedCodes, task.RejectedCodes)

	return err
}

// SaveCodes сохраняет коды в базе данных
func (d *Database) SaveCodes(codes []*models.Code) error {
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`
	INSERT INTO codes (value, task_id, status, scanned_at)
	VALUES (?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, code := range codes {
		_, err := stmt.Exec(code.Value, code.TaskID, code.Status, code.ScannedAt)
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}

// GetTaskByID получает задание по ID
func (d *Database) GetTaskByID(id string) (*models.Task, error) {
	task := &models.Task{}
	err := d.db.QueryRow(`
    SELECT id, gtin, gtin_name, date, batch_number, total_codes, source_type, 
           status, created_at, started_at, completed_at, 
           scanned_codes, rejected_codes
    FROM tasks WHERE id = ?`, id).Scan(
		&task.ID, &task.GTIN, &task.GTINName, &task.Date, &task.BatchNumber, &task.TotalCodes,
		&task.SourceType, &task.Status, &task.CreatedAt, &task.StartedAt,
		&task.CompletedAt, &task.ScannedCodes, &task.RejectedCodes)

	if err != nil {
		return nil, err
	}

	return task, nil
}

// GetAllTasks получает все задания
func (d *Database) GetAllTasks() ([]*models.Task, error) {
	rows, err := d.db.Query(`
    SELECT id, gtin, gtin_name, date, batch_number, total_codes, source_type, 
           status, created_at, started_at, completed_at, 
           scanned_codes, rejected_codes
    FROM tasks ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tasks := []*models.Task{}
	for rows.Next() {
		task := &models.Task{}
		err := rows.Scan(
			&task.ID, &task.GTIN, &task.GTINName, &task.Date, &task.BatchNumber, &task.TotalCodes,
			&task.SourceType, &task.Status, &task.CreatedAt, &task.StartedAt,
			&task.CompletedAt, &task.ScannedCodes, &task.RejectedCodes)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return tasks, nil
}

// SetActiveTask устанавливает активное задание
func (d *Database) SetActiveTask(taskID string) error {
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Удаляем текущее активное задание
	_, err = tx.Exec("DELETE FROM active_task")
	if err != nil {
		return err
	}

	// Устанавливаем новое активное задание
	_, err = tx.Exec("INSERT INTO active_task (task_id) VALUES (?)", taskID)
	if err != nil {
		return err
	}

	// Обновляем статус задания
	_, err = tx.Exec(`
	UPDATE tasks SET status = ?, started_at = ? WHERE id = ?`,
		models.StatusActive, time.Now(), taskID)
	if err != nil {
		return err
	}

	return tx.Commit()
}

// GetActiveTask возвращает ID активного задания
func (d *Database) GetActiveTask() (string, error) {
	var taskID string
	err := d.db.QueryRow("SELECT task_id FROM active_task LIMIT 1").Scan(&taskID)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return taskID, err
}

// GetCodesByTaskID получает все коды задания
func (d *Database) GetCodesByTaskID(taskID string) ([]*models.Code, error) {
	rows, err := d.db.Query(`
	SELECT value, task_id, status, scanned_at
	FROM codes WHERE task_id = ?`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	codes := []*models.Code{}
	for rows.Next() {
		code := &models.Code{}
		err := rows.Scan(&code.Value, &code.TaskID, &code.Status, &code.ScannedAt)
		if err != nil {
			return nil, err
		}
		codes = append(codes, code)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return codes, nil
}

// internal/db/sqlite.go (дополнение)

// GetCodesByValue получает коды по значению
func (d *Database) GetCodesByValue(taskID, value string) ([]*models.Code, error) {
	rows, err := d.db.Query(`
	SELECT value, task_id, status, scanned_at
	FROM codes WHERE task_id = ? AND value = ?`, taskID, value)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	codes := []*models.Code{}
	for rows.Next() {
		code := &models.Code{}
		err := rows.Scan(&code.Value, &code.TaskID, &code.Status, &code.ScannedAt)
		if err != nil {
			return nil, err
		}
		codes = append(codes, code)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return codes, nil
}

// UpdateCodeStatus обновляет статус кода
func (d *Database) UpdateCodeStatus(taskID, value, status string, timestamp time.Time) error {
	_, err := d.db.Exec(`
	UPDATE codes SET status = ?, scanned_at = ? 
	WHERE task_id = ? AND value = ?`, status, timestamp, taskID, value)
	return err
}

// IncrementScannedCount увеличивает счетчик отсканированных кодов в задании
func (d *Database) IncrementScannedCount(taskID string) error {
	_, err := d.db.Exec(`
	UPDATE tasks SET scanned_codes = scanned_codes + 1 
	WHERE id = ?`, taskID)
	return err
}

// IncrementRejectedCount увеличивает счетчик отбракованных кодов в задании
func (d *Database) IncrementRejectedCount(taskID string) error {
	_, err := d.db.Exec(`
	UPDATE tasks SET rejected_codes = rejected_codes + 1 
	WHERE id = ?`, taskID)
	return err
}

// UpdateTask обновляет задание
func (d *Database) UpdateTask(task *models.Task) error {
	_, err := d.db.Exec(`
    UPDATE tasks SET 
        gtin = ?, gtin_name = ?, date = ?, batch_number = ?, total_codes = ?, source_type = ?,
        status = ?, started_at = ?, completed_at = ?,
        scanned_codes = ?, rejected_codes = ?
    WHERE id = ?`,
		task.GTIN, task.GTINName, task.Date, task.BatchNumber, task.TotalCodes, task.SourceType,
		task.Status, task.StartedAt, task.CompletedAt,
		task.ScannedCodes, task.RejectedCodes, task.ID)
	return err
}

// ClearActiveTask удаляет активное задание
func (d *Database) ClearActiveTask() error {
	_, err := d.db.Exec("DELETE FROM active_task")
	return err
}

// GetSettings получает текущие настройки
func (d *Database) GetSettings() (*models.Settings, error) {
	settings := &models.Settings{}
	err := d.db.QueryRow(`
	SELECT id, delay_before_reject, reject_duration, scan_interval, updated_at
	FROM settings ORDER BY id DESC LIMIT 1`).Scan(
		&settings.ID,
		&settings.DelayBeforeReject,
		&settings.RejectDuration,
		&settings.ScanInterval,
		&settings.UpdatedAt)

	if err != nil {
		return nil, err
	}

	return settings, nil
}

// UpdateSettings обновляет настройки
func (d *Database) UpdateSettings(settings *models.Settings) error {
	settings.UpdatedAt = time.Now()

	_, err := d.db.Exec(`
	UPDATE settings SET
		delay_before_reject = ?,
		reject_duration = ?,
		scan_interval = ?,
		updated_at = ?
	WHERE id = ?`,
		settings.DelayBeforeReject,
		settings.RejectDuration,
		settings.ScanInterval,
		settings.UpdatedAt,
		settings.ID)

	return err
}

// ==================== МЕТОДЫ ДЛЯ АГРЕГАЦИИ ====================

// SaveAggregationTask сохраняет задачу агрегации в базе данных
func (d *Database) SaveAggregationTask(task *models.AggregationTask) error {
	_, err := d.db.Exec(`
    INSERT INTO aggregation_tasks (
        id, document_id, status, division, destination_n, manufacturer_name, manufacturer_inn, data, batch,
        gtin_name, gtin, gtin_group, line_id, level, l01_template, mode,
        l_00_all, l_01_all, l_02_all, l_00_per_01, l_01_per_02,
        l_00_processed, l_01_created, l_02_created,
        created_at, updated_at, started_at, finished_at
    ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		task.ID, task.DocumentID, task.Status, task.Division, task.DestinationN, task.ManufacturerName, task.ManufacturerINN,
		task.Data, task.Batch, task.GTINName, task.GTIN, task.GTINGroup, task.LineID,
		task.Level, task.L01Template, task.Mode,
		task.L00All, task.L01All, task.L02All, task.L00Per01, task.L01Per02,
		task.L00Processed, task.L01Created, task.L02Created,
		task.CreatedAt, task.UpdatedAt, task.StartedAt, task.FinishedAt)

	return err
}

// SaveAggregationCodes сохраняет коды агрегации в базе данных
func (d *Database) SaveAggregationCodes(codes []*models.AggregationCode) error {
	if len(codes) == 0 {
		return nil
	}

	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`
	INSERT INTO aggregation_codes (task_id, code, level, status, parent_code_id, created_at, used_at)
	VALUES (?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, code := range codes {
		// ID будет автоматически присвоен базой данных (AUTOINCREMENT)
		_, err := stmt.Exec(code.TaskID, code.Code, code.Level,
			code.Status, code.ParentCodeID, code.CreatedAt, code.UsedAt)
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}

// GetAggregationTaskByID получает задачу агрегации по ID
func (d *Database) GetAggregationTaskByID(id string) (*models.AggregationTask, error) {
	task := &models.AggregationTask{}
	err := d.db.QueryRow(`
    SELECT id, document_id, status, division, destination_n, manufacturer_name, manufacturer_inn, data, batch,
           gtin_name, gtin, gtin_group, line_id, level, l01_template, mode,
           l_00_all, l_01_all, l_02_all, l_00_per_01, l_01_per_02,
           l_00_processed, l_01_created, l_02_created,
           created_at, updated_at, started_at, finished_at
    FROM aggregation_tasks WHERE id = ?`, id).Scan(
		&task.ID, &task.DocumentID, &task.Status, &task.Division, &task.DestinationN, &task.ManufacturerName, &task.ManufacturerINN,
		&task.Data, &task.Batch, &task.GTINName, &task.GTIN, &task.GTINGroup, &task.LineID,
		&task.Level, &task.L01Template, &task.Mode,
		&task.L00All, &task.L01All, &task.L02All, &task.L00Per01, &task.L01Per02,
		&task.L00Processed, &task.L01Created, &task.L02Created,
		&task.CreatedAt, &task.UpdatedAt, &task.StartedAt, &task.FinishedAt)

	if err != nil {
		return nil, err
	}

	return task, nil
}

// GetAggregationCodesByTaskID получает все коды агрегации для задачи
func (d *Database) GetAggregationCodesByTaskID(taskID string) ([]*models.AggregationCode, error) {
	rows, err := d.db.Query(`
	SELECT id, task_id, code, level, status, parent_code_id, created_at, used_at
	FROM aggregation_codes WHERE task_id = ? ORDER BY level, created_at`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	codes := []*models.AggregationCode{}
	for rows.Next() {
		code := &models.AggregationCode{}
		err := rows.Scan(&code.ID, &code.TaskID, &code.Code, &code.Level,
			&code.Status, &code.ParentCodeID, &code.CreatedAt, &code.UsedAt)
		if err != nil {
			return nil, err
		}
		codes = append(codes, code)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return codes, nil
}

// GetAggregationCodesByLevel получает коды агрегации по уровню и статусу
func (d *Database) GetAggregationCodesByLevel(taskID, level, status string) ([]*models.AggregationCode, error) {
	query := `
	SELECT id, task_id, code, level, status, parent_code_id, created_at, used_at
	FROM aggregation_codes WHERE task_id = ? AND level = ?`
	args := []interface{}{taskID, level}

	if status != "" {
		query += " AND status = ?"
		args = append(args, status)
	}

	query += " ORDER BY created_at"

	rows, err := d.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	codes := []*models.AggregationCode{}
	for rows.Next() {
		code := &models.AggregationCode{}
		err := rows.Scan(&code.ID, &code.TaskID, &code.Code, &code.Level,
			&code.Status, &code.ParentCodeID, &code.CreatedAt, &code.UsedAt)
		if err != nil {
			return nil, err
		}
		codes = append(codes, code)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return codes, nil
}

// GetAggregationCodesByValue получает коды агрегации по значению кода
func (d *Database) GetAggregationCodesByValue(taskID string, codes []string) ([]*models.AggregationCode, error) {
	if len(codes) == 0 {
		return []*models.AggregationCode{}, nil
	}

	// Создаем плейсхолдеры для IN условия
	placeholders := make([]string, len(codes))
	args := []interface{}{taskID}

	for i, code := range codes {
		placeholders[i] = "?"
		args = append(args, code)
	}

	query := fmt.Sprintf(`
	SELECT id, task_id, code, level, status, parent_code_id, created_at, used_at
	FROM aggregation_codes 
	WHERE task_id = ? AND code IN (%s)
	ORDER BY code`, strings.Join(placeholders, ","))

	rows, err := d.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := []*models.AggregationCode{}
	for rows.Next() {
		code := &models.AggregationCode{}
		err := rows.Scan(&code.ID, &code.TaskID, &code.Code, &code.Level,
			&code.Status, &code.ParentCodeID, &code.CreatedAt, &code.UsedAt)
		if err != nil {
			return nil, err
		}
		result = append(result, code)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return result, nil
}

// CountL01CodesByL02Parent подсчитывает количество L01 кодов, привязанных к определенному L02 коду
func (d *Database) CountL01CodesByL02Parent(taskID string, l02ID int) (int, error) {
	var count int
	query := `
	SELECT COUNT(*) 
	FROM aggregation_codes 
	WHERE task_id = ? AND level = 'l_01' AND parent_code_id = ?`

	err := d.db.QueryRow(query, taskID, l02ID).Scan(&count)
	if err != nil {
		return 0, err
	}

	return count, nil
}

// CountL00CodesByL01Parent подсчитывает количество L00 кодов, привязанных к определенному L01 коду
func (d *Database) CountL00CodesByL01Parent(l01ID int) (int, error) {
	var count int
	query := `
	SELECT COUNT(*) 
	FROM aggregation_codes 
	WHERE level = 'l_00' AND parent_code_id = ?`

	err := d.db.QueryRow(query, l01ID).Scan(&count)
	if err != nil {
		return 0, err
	}

	return count, nil
}

// GetL01CodeByL00Code находит L01 код по L00 коду во всех задачах
func (d *Database) GetL01CodeByL00Code(l00Code string) (*models.AggregationCode, *models.AggregationTask, error) {
	// Сначала находим L00 код во всех задачах
	query := `
	SELECT id, task_id, code, level, status, parent_code_id, created_at, used_at
	FROM aggregation_codes 
	WHERE code = ? AND level = 'l_00'
	LIMIT 1`

	var l00 models.AggregationCode
	err := d.db.QueryRow(query, l00Code).Scan(
		&l00.ID, &l00.TaskID, &l00.Code, &l00.Level,
		&l00.Status, &l00.ParentCodeID, &l00.CreatedAt, &l00.UsedAt)

	if err == sql.ErrNoRows {
		return nil, nil, fmt.Errorf("L00 код '%s' не найден", l00Code)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("ошибка поиска L00 кода: %v", err)
	}

	if l00.ParentCodeID == nil {
		return nil, nil, fmt.Errorf("L00 код '%s' не привязан к L01", l00Code)
	}

	// Теперь находим L01 код по ID
	l01Query := `
	SELECT id, task_id, code, level, status, parent_code_id, created_at, used_at
	FROM aggregation_codes 
	WHERE id = ? AND level = 'l_01'`

	var l01Code models.AggregationCode
	err = d.db.QueryRow(l01Query, *l00.ParentCodeID).Scan(
		&l01Code.ID, &l01Code.TaskID, &l01Code.Code, &l01Code.Level,
		&l01Code.Status, &l01Code.ParentCodeID, &l01Code.CreatedAt, &l01Code.UsedAt)

	if err == sql.ErrNoRows {
		return nil, nil, fmt.Errorf("L01 код с ID %d не найден", *l00.ParentCodeID)
	}
	if err != nil {
		return nil, nil, err
	}

	// Получаем информацию о задаче
	task, err := d.GetAggregationTaskByID(l01Code.TaskID)
	if err != nil {
		return nil, nil, fmt.Errorf("ошибка получения задачи: %v", err)
	}

	return &l01Code, task, nil
}

// UpdateAggregationTask обновляет задачу агрегации
func (d *Database) UpdateAggregationTask(task *models.AggregationTask) error {
	task.UpdatedAt = time.Now()

	_, err := d.db.Exec(`
    UPDATE aggregation_tasks SET 
        status = ?, l_00_processed = ?, l_01_created = ?, l_02_created = ?,
        updated_at = ?, started_at = ?, finished_at = ?
    WHERE id = ?`,
		task.Status, task.L00Processed, task.L01Created, task.L02Created,
		task.UpdatedAt, task.StartedAt, task.FinishedAt, task.ID)
	return err
}

// UpdateAggregationCodeStatus обновляет статус кода агрегации
func (d *Database) UpdateAggregationCodeStatus(id int, status string) error {
	usedAt := (*time.Time)(nil)
	if status == models.AggregationCodeStatusUsed {
		now := time.Now()
		usedAt = &now
	}

	_, err := d.db.Exec(`
	UPDATE aggregation_codes SET status = ?, used_at = ? 
	WHERE id = ?`, status, usedAt, id)
	return err
}

// UpdateAggregationCodeParent обновляет ParentCodeID кода агрегации
func (d *Database) UpdateAggregationCodeParent(id, parentID int) error {
	_, err := d.db.Exec(`
	UPDATE aggregation_codes SET parent_code_id = ? 
	WHERE id = ?`, parentID, id)
	return err
}

// ClearAggregationData очищает все данные агрегации
func (d *Database) ClearAggregationData() error {
	// Удаляем коды агрегации
	_, err := d.db.Exec("DELETE FROM aggregation_codes")
	if err != nil {
		return err
	}

	// Удаляем задачи агрегации
	_, err = d.db.Exec("DELETE FROM aggregation_tasks")
	if err != nil {
		return err
	}

	return nil
}

// GetActiveAggregationTask возвращает ID активной задачи агрегации
func (d *Database) GetActiveAggregationTask() (string, error) {
	var taskID string
	err := d.db.QueryRow("SELECT task_id FROM active_aggregation_task LIMIT 1").Scan(&taskID)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return taskID, err
}

// SetActiveAggregationTask устанавливает активную задачу агрегации
func (d *Database) SetActiveAggregationTask(taskID string) error {
	// Сначала очищаем предыдущую активную задачу
	if err := d.ClearActiveAggregationTask(); err != nil {
		return err
	}

	// Устанавливаем новую активную задачу
	_, err := d.db.Exec("INSERT INTO active_aggregation_task (task_id) VALUES (?)", taskID)
	return err
}

// ClearActiveAggregationTask удаляет активную задачу агрегации
func (d *Database) ClearActiveAggregationTask() error {
	_, err := d.db.Exec("DELETE FROM active_aggregation_task")
	return err
}

// GetAllAggregationTasks получает все задачи агрегации
func (d *Database) GetAllAggregationTasks() ([]*models.AggregationTask, error) {
	rows, err := d.db.Query(`
    SELECT id, document_id, status, division, destination_n, manufacturer_name, manufacturer_inn, data, batch,
           gtin_name, gtin, gtin_group, line_id, level, l01_template, mode,
           l_00_all, l_01_all, l_02_all, l_00_per_01, l_01_per_02,
           l_00_processed, l_01_created, l_02_created,
           created_at, updated_at, started_at, finished_at
    FROM aggregation_tasks ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tasks := []*models.AggregationTask{}
	for rows.Next() {
		task := &models.AggregationTask{}
		err := rows.Scan(
			&task.ID, &task.DocumentID, &task.Status, &task.Division, &task.DestinationN, &task.ManufacturerName, &task.ManufacturerINN,
			&task.Data, &task.Batch, &task.GTINName, &task.GTIN, &task.GTINGroup, &task.LineID,
			&task.Level, &task.L01Template, &task.Mode,
			&task.L00All, &task.L01All, &task.L02All, &task.L00Per01, &task.L01Per02,
			&task.L00Processed, &task.L01Created, &task.L02Created,
			&task.CreatedAt, &task.UpdatedAt, &task.StartedAt, &task.FinishedAt)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return tasks, nil
}

// GetLegacyAggregationTaskByID получает задачу агрегации по ID из старой версии БД (без manufacturer полей)
func (d *Database) GetLegacyAggregationTaskByID(id string) (*models.AggregationTask, error) {
	query := `
    SELECT id, document_id, status, division, destination_n, data, batch,
           gtin_name, gtin, line_id, level, l01_template, mode,
           l_00_all, l_01_all, l_02_all, l_00_per_01, l_01_per_02,
           l_00_processed, l_01_created, l_02_created,
           created_at, updated_at, started_at, finished_at
    FROM aggregation_tasks WHERE id = ?`

	task := &models.AggregationTask{}
	err := d.db.QueryRow(query, id).Scan(
		&task.ID, &task.DocumentID, &task.Status, &task.Division, &task.DestinationN, &task.Data, &task.Batch,
		&task.GTINName, &task.GTIN, &task.LineID, &task.Level, &task.L01Template, &task.Mode,
		&task.L00All, &task.L01All, &task.L02All, &task.L00Per01, &task.L01Per02,
		&task.L00Processed, &task.L01Created, &task.L02Created,
		&task.CreatedAt, &task.UpdatedAt, &task.StartedAt, &task.FinishedAt)

	if err != nil {
		return nil, err
	}

	// Устанавливаем пустые значения для manufacturer полей
	task.ManufacturerName = ""
	task.ManufacturerINN = ""
	task.GTINGroup = ""

	return task, nil
}
