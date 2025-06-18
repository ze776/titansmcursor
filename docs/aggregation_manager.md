# AggregationManager

## 1. Назначение и контекст
`AggregationManager` — центральный компонент, отвечающий за процесс агрегации кодов в упаковке (коробки **L01** и паллеты **L02**) на линии.

Он объединяет работу:
* базы данных (`internal/db`)
* скан-камеры (`internal/devices.Camera`)
* сетевого принтера (`internal/devices.NetworkPrinter`)
* бизнес-правил из модели задачи (`models.AggregationTask`)

Таким образом, класс выступает «оркестратором» между оборудованием и данными.

---

## 2. Жизненный цикл менеджера
```mermaid
graph TD
    Start[Начало работы приложения]
    subgraph Lifecycle
        A[SetTaskID] --> B[Start]
        B --> C[scanLoop]
        C -->|ctx.Done()| D[Stop]
    end
    Start --> A
    D --> End[Завершение]
```
1. **SetTaskID** – оператор (или импорт файла) выбирает активную задачу.
2. **Start**
   * подтягивает задачу из БД
   * подключается к камере и принтеру
   * запускает `scanLoop` в отдельной горутине
3. **scanLoop** – каждые *2 с* вызывает `performAggregationCycle` пока не придёт отмена контекста.
4. **Stop** – корректно закрывает соединения, таймеры и освобождает ресурсы.

---

## 3. Публичный API
| Метод | Назначение |
|-------|------------|
| `SetTaskID(id string)` | Установить/сменить текущую задачу агрегации |
| `Start() error` | Запустить цикл агрегации |
| `Stop() error` | Остановить цикл |
| `IsRunning() bool` | Проверить, работает ли менеджер |
| `ReprintLastLabel()` | Повторить печать последней этикетки |
| `ReprintByL00Code(code string)` | Найти этикетку L01 по L00-коду и напечатать |
| `GetLastPrintedLabelInfo()` | Получить сведения о последней печати |

> **Внутренние** методы (prefixed `perform*`, `reserve*`, `validate*` и т.д.) инкапсулированы в пакете и не должны вызываться снаружи.

---

## 4. Детальный разбор цикла `performAggregationCycle`
```mermaid
sequenceDiagram
    participant Cam as Камера
    participant AM as AggregationManager
    participant DB as База данных
    participant Ptr as Принтер

    AM->>AM: reserveL01Code()
    AM->>AM: reserveL02Code()
    Cam-->>AM: Scan()
    AM->>AM: processScannedResult()
    AM->>AM: checkAggregationLogic()
    alt Коды валидны
        AM->>AM: performL01Aggregation()
        AM->>DB: save/update L00 codes
        AM->>Ptr: print L01 label
        AM->>AM: processL02Aggregation()
        opt Паллета заполнена
            AM->>Ptr: print L02 label
        end
    else Ошибка/Нет кодов
        AM-->>AM: log & return
    end
```

### Шаги агрегации L01
1. **Проверка дубликатов** – `checkForDuplicates`
2. **Резервирование кода** – `reserveL01Code`
3. **Бизнес-валидация** – GTIN, наличие в БД (режим *predefined*)
4. **Печать этикетки** – `printL01Label`
5. **Сохранение состояния** – статус кодов, прогресс задачи

### Шаги агрегации L02
*Выполняются по мере накопления коробок*:
1. Привязка L01 к паллете (`updateL01ParentCode`)
2. Проверка лимита `L01Per02`
3. Печать паллетного шильда – `performL02LabelPrint`

---

## 5. Состояния и счётчики
```mermaid
stateDiagram-v2
    [*] --> Idle
    Idle --> Running: Start()
    Running --> PrintingL01: enough L00 codes
    PrintingL01 --> Running: success
    Running --> PrintingL02: pallet full
    PrintingL02 --> Running: success
    Running --> Idle: Stop()
```
* `processedCodes` – защита от повторной печати
* `reservedL01Code / reservedL02Code` – текущие «захваченные» коды
* `l01CountInL02` – прогресс заполнения паллеты

---

## 6. Точки для рефакторинга
| Проблема | Идея улучшения |
|----------|----------------|
| Один файл >1000 строк | Разбить на модули: `l01.go`, `l02.go`, `scanner.go`, `printer.go`, `state.go` |
| **SRP** нарушен (работа с БД, оборудованием, бизнес-логика в одном месте) | Ввести интерфейсы `Scanner`, `LabelPrinter`, `CodeRepository` |
| Тестируемость | Покрыть юнит-тестами через мок-интерфейсы |
| Жёсткие тайминги/`time.Sleep` | Использовать контексты или стратегию `Retry` |
| Повторяющиеся логи | Вынести шаблонные сообщения в helper-функции |

---

## 7. Рекомендации по следующему шагу
1. Добавить **godoc-комментарии** к экспортируемым методам (быстро и безопасно).
2. Выделить интерфейсы и переместить их в отдельный пакет `internal/aggregation/ports`.
3. Создать _unit tests_ на логику `checkAggregationLogic`, `performL01Aggregation`, `performL02LabelPrint`.
4. После появления тестов – постепенно дробить файл и устранять дублирование.

---

## 8. Автор и контакты
Документ составил: **Залоско Евгений Сергеевич**  
Email: <ze7694@gmail.com>  
Тел.: +7 999 139-20-90 (Telegram / WhatsApp) 