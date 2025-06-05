// internal/db/sqlite.go
package db

import (
	"database/sql"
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
