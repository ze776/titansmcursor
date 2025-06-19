// internal/logger/logger.go
package logger

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"

	"github.com/sirupsen/logrus"
)

// Field представляет поле для структурированного логирования
type Field struct {
	Key   string
	Value interface{}
}

// Logger представляет интерфейс для логирования
type Logger interface {
	Debug(args ...interface{})
	Debugf(format string, args ...interface{})
	Info(args ...interface{})
	Infof(format string, args ...interface{})
	Warn(args ...interface{})
	Warnf(format string, args ...interface{})
	Error(args ...interface{})
	Errorf(format string, args ...interface{})
	Fatal(args ...interface{})
	Fatalf(format string, args ...interface{})
	WithFields(fields ...Field) Logger
}

// LoggerImpl реализует интерфейс Logger с использованием logrus
type LoggerImpl struct {
	logger *logrus.Logger
	entry  *logrus.Entry
}

// New создает новый экземпляр логгера
func New(level string, outputs ...io.Writer) Logger {
	logger := logrus.New()

	// Устанавливаем формат
	logger.SetFormatter(&logrus.TextFormatter{
		FullTimestamp:   true,
		TimestampFormat: "2006-01-02 15:04:05",
		ForceColors:     true,
	})

	// Устанавливаем уровень логирования
	logLevel, err := logrus.ParseLevel(level)
	if err != nil {
		logLevel = logrus.InfoLevel
	}
	logger.SetLevel(logLevel)

	// Если не указаны выходы, используем stdout
	if len(outputs) == 0 {
		logger.SetOutput(os.Stdout)
	} else if len(outputs) == 1 {
		logger.SetOutput(outputs[0])
	} else {
		// Если несколько выходов, используем MultiWriter
		multiWriter := io.MultiWriter(outputs...)
		logger.SetOutput(multiWriter)
	}

	return &LoggerImpl{
		logger: logger,
		entry:  logrus.NewEntry(logger),
	}
}

// Debug логирует сообщение с уровнем Debug
func (l *LoggerImpl) Debug(args ...interface{}) {
	l.entry.Debug(args...)
}

// Debugf логирует отформатированное сообщение с уровнем Debug
func (l *LoggerImpl) Debugf(format string, args ...interface{}) {
	l.entry.Debugf(format, args...)
}

// Info логирует сообщение с уровнем Info
func (l *LoggerImpl) Info(args ...interface{}) {
	l.entry.Info(args...)
}

// Infof логирует отформатированное сообщение с уровнем Info
func (l *LoggerImpl) Infof(format string, args ...interface{}) {
	l.entry.Infof(format, args...)
}

// Warn логирует сообщение с уровнем Warn
func (l *LoggerImpl) Warn(args ...interface{}) {
	l.entry.Warn(args...)
}

// Warnf логирует отформатированное сообщение с уровнем Warn
func (l *LoggerImpl) Warnf(format string, args ...interface{}) {
	l.entry.Warnf(format, args...)
}

// Error логирует сообщение с уровнем Error
func (l *LoggerImpl) Error(args ...interface{}) {
	l.entry.Error(args...)
}

// Errorf логирует отформатированное сообщение с уровнем Error
func (l *LoggerImpl) Errorf(format string, args ...interface{}) {
	l.entry.Errorf(format, args...)
}

// Fatal логирует сообщение с уровнем Fatal
func (l *LoggerImpl) Fatal(args ...interface{}) {
	l.entry.Fatal(args...)
}

// Fatalf логирует отформатированное сообщение с уровнем Fatal
func (l *LoggerImpl) Fatalf(format string, args ...interface{}) {
	l.entry.Fatalf(format, args...)
}

// WithFields добавляет поля к логгеру
func (l *LoggerImpl) WithFields(fields ...Field) Logger {
	logrusFields := logrus.Fields{}
	for _, field := range fields {
		logrusFields[field.Key] = field.Value
	}

	return &LoggerImpl{
		logger: l.logger,
		entry:  l.entry.WithFields(logrusFields),
	}
}

// SetupFileLogging настраивает логирование в файл
func SetupFileLogging(logDir, filename string) (io.Writer, error) {
	// Создаем директорию для логов, если она не существует
	if err := os.MkdirAll(logDir, 0755); err != nil {
		return nil, err
	}

	// Открываем файл лога
	logFile, err := os.OpenFile(
		filepath.Join(logDir, filename),
		os.O_CREATE|os.O_WRONLY|os.O_APPEND,
		0666,
	)
	if err != nil {
		return nil, err
	}

	return logFile, nil
}

// GetCallerInfo возвращает информацию о вызывающей функции
func GetCallerInfo(skip int) string {
	_, file, line, ok := runtime.Caller(skip)
	if !ok {
		return "unknown"
	}
	return filepath.Base(file) + ":" + strconv.Itoa(line)
}
