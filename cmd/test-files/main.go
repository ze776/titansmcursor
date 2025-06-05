package main

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/fatih/color"

	"ezline/internal/config"
	"ezline/internal/logger"
	"ezline/internal/models"
	"ezline/internal/service"
)

func main() {
	// 1. Загрузка конфигурации
	cfg, err := config.LoadConfig("config.json")
	if err != nil {
		fmt.Printf("Ошибка загрузки конфигурации: %v\n", err)
		return
	}

	// 2. Инициализация логгера (только консоль)
	log := logger.New("info", os.Stdout)

	// 3. Создание FileManager
	fileManager := service.NewFileManager(cfg.IncomingDir, cfg.OutgoingDir, cfg.ArchiveDir, cfg.LineID, log)

	// 4. Получение списка файлов OUT_MARK
	markFiles, err := fileManager.ListMarkFiles()
	if err != nil {
		fmt.Printf("Ошибка получения списка файлов: %v\n", err)
		return
	}
	if len(markFiles) == 0 {
		fmt.Println("Нет доступных файлов OUT_MARK в папке incoming.")
		return
	}

	fmt.Println("\nДоступные файлы OUT_MARK:")
	for i, f := range markFiles {
		fmt.Printf("[%d] %s\n", i+1, f)
	}

	// 5. Ввод номера файла
	fmt.Print("\nВведите номер файла для генерации OUT_SERIALIZATION: ")
	reader := bufio.NewReader(os.Stdin)
	input, _ := reader.ReadString('\n')
	input = strings.TrimSpace(input)
	idx, err := strconv.Atoi(input)
	if err != nil || idx < 1 || idx > len(markFiles) {
		fmt.Println("Некорректный номер файла.")
		return
	}
	selectedFile := markFiles[idx-1]
	fmt.Printf("Выбран файл: %s\n", selectedFile)

	// 6. Чтение выбранного файла
	task, codes, err := fileManager.ParseMarkFile(selectedFile)
	if err != nil {
		fmt.Printf("Ошибка разбора файла: %v\n", err)
		return
	}

	// Все коды считаем отсканированными
	for _, code := range codes {
		code.Status = models.CodeStatusScanned
	}

	// 7. Генерация OUT_SERIALIZATION
	outPath, err := fileManager.GenerateSerializationFile(task, codes)
	if err != nil {
		fmt.Printf("Ошибка генерации OUT_SERIALIZATION: %v\n", err)
		return
	}

	// 8. Сообщение об успехе
	color.Green("\nФайл OUT_SERIALIZATION успешно создан: %s\n", outPath)
}
