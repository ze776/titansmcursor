# TODO: Рефакторинг AggregationManager

## 1. Слой интеграций
- [ ] Создать `internal/service/camera_service.go`
- [ ] Создать `internal/service/printer_service.go`
- [ ] Перенести туда логику подключения, переподключения и ретраев

## 2. Репозитории
- [ ] `CodeRepository` – вся работа с таблицей codes
- [ ] `TaskRepository` – вся работа с таблицей tasks (AggregationTask)

## 3. Логика домена
- [ ] `CodeReservation` – резервирование L01/L02
- [ ] `AggregationValidator` – проверки количества, GTIN, дубликатов
- [ ] `ProgressTracker` – обновление счётчиков задачи

## 4. Упрощённый AggregationManager
- [ ] Оставить только оркестрацию: цикл, вызовы сервисов, обработку ошибок
- [ ] Цель – ≈150 строк кода

## 5. Генерация этикеток
- [ ] Создать пакет `internal/labelgen` для BoxLabel и PalletLabel
- [ ] Вынести шаблонную логику из менеджера

## 6. Покрытие тестами
- [ ] Unit-тесты для `AggregationValidator`
- [ ] Моки для Camera/Printer в тестах менеджера

## 7. Чистка старого кода
- [ ] Удалить неиспользуемые поля/методы из AggregationManager
- [ ] Привести логи к единому формату

---

Контакты для документации
Залоско Евгений Сергеевич – ze7694@gmail.com, +7 999 139-20-90 (Telegram, WhatsApp) 