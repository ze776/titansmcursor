# План реализации режима Агрегации

## Обновление от 15.06.2025

С учетом полной спецификации файлов `IN_AGGREGATION` (см. [docs-aggregation-files.md](docs-aggregation-files.md)) план существенно обновлен.

## Архитектура агрегации

### Текущий режим (Сериализация)
- Датчик срабатывает → сканируется 1 код → проверяется в БД → код проходит/отбраковывается
- Входящие файлы: `OUT_MARK_*.xml`
- Принцип: 1 срабатывание датчика = 1 код

### Новый режим (Агрегация)
- Входящие файлы: `IN_AGGREGATION_*.xml` 
- Два режима получения кодов:
  - `predefined` - коды известны заранее (из файла)
  - `scan_on_fly` - коды сканируются в процессе
- Два уровня агрегации:
  - `box_only` - товары → коробки
  - `full` - товары → коробки → паллеты

## План реализации (обновленный)

### 1. Парсер файлов агрегации
**Приоритет: ВЫСОКИЙ**

```go
// internal/models/aggregation.go
type AggregationFile struct {
    // Базовая информация (как в OUT_MARK)
    Division      string `xml:"division"`
    DestinationN  string `xml:"destination_N"`
    Data          string `xml:"data"`
    Batch         string `xml:"batch"`
    DocumentID    string `xml:"document_id"`
    GtinN         string `xml:"gtin_N"`
    Gtin          string `xml:"gtin"`
    LineID        string `xml:"line_id"`
    
    // Количественная информация (всегда все поля)
    CodeDivision struct {
        L00All    int `xml:"l_00_all"`    // Индивидуальные коды
        L01All    int `xml:"l_01_all"`    // Групповые упаковки
        L02All    int `xml:"l_02_all"`    // Транспортные упаковки
        L00Per01  int `xml:"l_00_per_01"` // Товаров в группу
        L01Per02  int `xml:"l_01_per_02"` // Групп в транспорт
    } `xml:"code_division"`
    
    // Настройки агрегации
    AggregationSettings struct {
        Level string `xml:"aggregation_level"` // full | box_only
        L01Template string `xml:"l01_template"` // group | transport
        Mode string `xml:"aggregation_mode"`   // predefined | scan_on_fly
    } `xml:"aggregation_settings"`
    
    // Коды для агрегации
    CodesL00 []Code `xml:"codes_l00>code"`
    CodesL01 []Code `xml:"codes_l01>code"`
    CodesL02 []Code `xml:"codes_l02>code"`
}
```

### 2. Валидация файлов агрегации
**Приоритет: ВЫСОКИЙ**

```go
// internal/service/aggregation_validator.go
func ValidateAggregationFile(af *AggregationFile) error {
    // Общие проверки
    if af.CodeDivision.L00Per01 <= 0 {
        return errors.New("l_00_per_01 должно быть больше 0")
    }
    
    // Проверки для box_only
    if af.AggregationSettings.Level == "box_only" {
        if af.CodeDivision.L02All != 0 {
            return errors.New("при box_only l_02_all должно быть 0")
        }
        if af.CodeDivision.L01Per02 != 0 {
            return errors.New("при box_only l_01_per_02 должно быть 0")
        }
    }
    
    // Проверки для full
    if af.AggregationSettings.Level == "full" {
        if af.CodeDivision.L02All <= 0 {
            return errors.New("при full l_02_all должно быть больше 0")
        }
        if af.CodeDivision.L01Per02 <= 0 {
            return errors.New("при full l_01_per_02 должно быть больше 0")
        }
        // Математическая проверка
        if af.CodeDivision.L01All != af.CodeDivision.L02All * af.CodeDivision.L01Per02 {
            return errors.New("неверная математика: l_01_all != l_02_all × l_01_per_02")
        }
    }
    
    // Проверки для predefined
    if af.AggregationSettings.Mode == "predefined" {
        if af.CodeDivision.L00All <= 0 {
            return errors.New("при predefined l_00_all должно быть больше 0")
        }
        if af.CodeDivision.L00All != af.CodeDivision.L01All * af.CodeDivision.L00Per01 {
            return errors.New("неверная математика: l_00_all != l_01_all × l_00_per_01")
        }
        if len(af.CodesL00) != af.CodeDivision.L00All {
            return errors.New("количество кодов l_00 не совпадает с l_00_all")
        }
    }
    
    // Проверки для scan_on_fly
    if af.AggregationSettings.Mode == "scan_on_fly" {
        if af.CodeDivision.L00All != 0 {
            return errors.New("при scan_on_fly l_00_all должно быть 0")
        }
        if len(af.CodesL00) > 0 {
            return errors.New("при scan_on_fly коды l_00 должны отсутствовать")
        }
    }
    
    return nil
}
```

### 3. Модель агрегации в БД
**Приоритет: ВЫСОКИЙ**

```go
// internal/models/aggregation_task.go
type AggregationTask struct {
    ID          string    `db:"id" json:"id"`
    DocumentID  string    `db:"document_id" json:"document_id"`
    Status      string    `db:"status" json:"status"` // pending|processing|completed|error
    
    // Настройки из файла
    Level       string    `db:"level" json:"level"`         // box_only|full
    L01Template string    `db:"l01_template" json:"l01_template"` // group|transport
    Mode        string    `db:"mode" json:"mode"`           // predefined|scan_on_fly
    
    // Количественная информация
    L00All      int       `db:"l_00_all" json:"l_00_all"`
    L01All      int       `db:"l_01_all" json:"l_01_all"`
    L02All      int       `db:"l_02_all" json:"l_02_all"`
    L00Per01    int       `db:"l_00_per_01" json:"l_00_per_01"`
    L01Per02    int       `db:"l_01_per_02" json:"l_01_per_02"`
    
    // Прогресс
    L00Processed int      `db:"l_00_processed" json:"l_00_processed"`
    L01Created   int      `db:"l_01_created" json:"l_01_created"`
    L02Created   int      `db:"l_02_created" json:"l_02_created"`
    
    CreatedAt   time.Time `db:"created_at" json:"created_at"`
    UpdatedAt   time.Time `db:"updated_at" json:"updated_at"`
}

type AggregationCode struct {
    ID           string `db:"id" json:"id"`
    TaskID       string `db:"task_id" json:"task_id"`
    Code         string `db:"code" json:"code"`
    Level        string `db:"level" json:"level"`        // l_00|l_01|l_02
    Status       string `db:"status" json:"status"`      // pending|used|rejected
    ParentCodeID string `db:"parent_code_id" json:"parent_code_id"` // для связи уровней
    CreatedAt    time.Time `db:"created_at" json:"created_at"`
}
```

### 4. Сервис агрегации
**Приоритет: ВЫСОКИЙ**

```go
// internal/service/aggregation_service.go
type AggregationService struct {
    db     *sql.DB
    logger *logrus.Logger
    scanner *ScannerManager
}

func (s *AggregationService) ProcessAggregationFile(filePath string) error {
    // 1. Парсить файл
    // 2. Валидировать
    // 3. Создать AggregationTask в БД
    // 4. Загрузить коды в БД
    // 5. Запустить процесс агрегации
}

func (s *AggregationService) StartAggregation(taskID string) error {
    task, err := s.GetAggregationTask(taskID)
    if err != nil {
        return err
    }
    
    switch task.Mode {
    case "predefined":
        return s.ProcessPredefinedCodes(task)
    case "scan_on_fly":
        return s.ProcessScanOnFly(task)
    }
}

func (s *AggregationService) ProcessPredefinedCodes(task *AggregationTask) error {
    // Коды уже в БД, нужно только агрегировать
    return s.AggregateByBatches(task)
}

func (s *AggregationService) ProcessScanOnFly(task *AggregationTask) error {
    // Запустить сканирование + агрегацию в реальном времени
    return s.StartScanning(task)
}
```

### 5. Интеграция с файловой системой
**Приоритет: СРЕДНИЙ**

- Мониторинг папки `\\[IP]\incoming` для файлов `IN_AGGREGATION_*.xml`
- Обработка файлов и создание задач агрегации
- Генерация результатов в `\\[IP]\outgoing` как `OUT_AGGREGATION_*.xml`

### 6. Веб-интерфейс
**Приоритет: СРЕДНИЙ**

- Страница `/aggregation`
- Список задач агрегации с прогрессом
- Кнопки старт/стоп/пауза
- Отображение статистики в реальном времени

### 7. Генерация результатов
**Приоритет: СРЕДНИЙ**

```go
// internal/service/aggregation_result_generator.go
func GenerateAggregationResult(taskID string) error {
    // Генерировать OUT_AGGREGATION_LVL1_*.xml для уровня коробок
    // Генерировать OUT_AGGREGATION_LVL2_*.xml для уровня паллет (при full)
}
```

## Этапы разработки

### Этап 1: Базовая инфраструктура (1-2 дня)
- [x] Создать документацию файлов агрегации
- [ ] Парсер файлов IN_AGGREGATION
- [ ] Валидатор файлов
- [ ] Модели БД для агрегации
- [ ] Миграции БД

### Этап 2: Логика агрегации (2-3 дня)
- [ ] Сервис агрегации
- [ ] Интеграция со сканером
- [ ] Обработка режима `predefined`
- [ ] Обработка режима `scan_on_fly`

### Этап 3: Интеграция и UI (1-2 дня)
- [ ] Мониторинг файлов
- [ ] Веб-интерфейс
- [ ] Генерация результатов

### Этап 4: Тестирование (1 день)
- [ ] Утилита `cmd/test-aggregation`
- [ ] Интеграционные тесты
- [ ] Тестирование с реальными файлами

## Файлы для создания

```
internal/
├── models/
│   ├── aggregation_file.go      # Модель файла агрегации
│   └── aggregation_task.go      # Модели БД
├── service/
│   ├── aggregation_service.go   # Основной сервис
│   ├── aggregation_validator.go # Валидация
│   └── aggregation_result.go    # Генерация результатов
└── web/
    └── aggregation_handler.go   # HTTP обработчики

cmd/
└── test-aggregation/
    └── main.go                  # Утилита тестирования

migrations/
└── 004_add_aggregation_tables.sql

templates/
└── aggregation.html             # Веб-интерфейс
```

## Контакты

**Залоско Евгений Сергеевич**
- Email: ze7694@gmail.com
- Телефон: +79991392090
- Telegram/WhatsApp 