// examples/sensor_monitor_example.go
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"ezline/internal/devices"
)

func main() {
	log.Println("Запуск примера мониторинга датчика...")

	// Создаем мок PLC
	plc := devices.NewMockPLC()

	// Получаем мок-клиент для настройки
	mockClient := plc.GetMockClient()
	if mockClient == nil {
		log.Fatal("Не удалось получить мок-клиент")
	}

	// Адрес датчика продукта (такой же как в конфигурации)
	sensorAddress := uint16(8256)

	// Создаем монитор датчика с интервалом 5мс
	monitor := plc.NewSensorMonitor(sensorAddress, 5*time.Millisecond)

	// Запускаем монитор
	if err := monitor.Start(); err != nil {
		log.Fatalf("Ошибка при запуске монитора: %v", err)
	}

	// Обрабатываем завершение программы
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Канал для обработки сигналов завершения
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// Запускаем горутину для обработки событий
	go processEvents(ctx, monitor.Events())

	// Симулируем изменения датчика - эмулирует прохождение продуктов
	// Шаблон: 0->1->0->1->0 с интервалом 500мс
	log.Println("Запуск симуляции датчика...")
	mockClient.SimulateSensorChanges(sensorAddress, []byte{0, 1, 0, 1, 0}, 500*time.Millisecond)

	// Ожидаем сигнала завершения
	<-sigChan
	log.Println("Получен сигнал завершения...")

	// Останавливаем симуляцию
	mockClient.StopSimulation()

	// Останавливаем монитор
	monitor.Stop()

	log.Println("Пример завершен")
}

// processEvents обрабатывает события датчика
func processEvents(ctx context.Context, events <-chan bool) {
	var eventCount int

	for {
		select {
		case <-ctx.Done():
			return
		case <-events:
			eventCount++
			log.Printf("СОБЫТИЕ: Обнаружен продукт #%d", eventCount)

			// Эмулируем обработку продукта
			log.Println("Сканирование продукта...")
			time.Sleep(100 * time.Millisecond)
			log.Println("Продукт успешно обработан")
		}
	}
}
