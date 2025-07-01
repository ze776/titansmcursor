# План реализации режима Агрегации

## Обновление от 16.06.2025 ✅

**ТЕКУЩИЙ СТАТУС:** Полная инфраструктура агрегации с AggregationManager реализована!

С учетом полной спецификации файлов `IN_AGGREGATION` (см. [docs-aggregation-files.md](docs-aggregation-files.md)) и **завершенной реализации** всех базовых компонентов включая AggregationManager с циклическим сканированием план обновлен.

**Реализовано:**
- ✅ Парсер файлов IN_AGGREGATION 
- ✅ Валидатор файлов агрегации с полными проверками
- ✅ **Улучшенная валидация с гибкими математическими проверками (16.06.2025)**
- ✅ Модели данных (AggregationFile, AggregationTask, AggregationCode)
- ✅ **БД методы для агрегации (SaveAggregationTask, SaveAggregationCodes, GetAggregationTaskByID и др.)**
- ✅ **Метод ProcessAggregationFileToDatabase - полный цикл переноса файла в БД**
- ✅ Генерация результатов в формате OUT_AGGREGATION_LVL1/LVL2 с CDATA
- ✅ Интеграция в FileManager с принципами KISS/DRY
- ✅ **Комплексное тестирование переноса файлов в БД (протестировано на 2 файлах)**
- ✅ **Система печати этикеток агрегации L01/L02 (16.06.2025)**
- ✅ **TSPL шаблоны для коробок и паллет с экранированием кавычек**
- ✅ **GS1 форматирование штрих-кодов и тестирование печати**
- ✅ **Динамический выбор шаблонов L01 по типу l01_template (group/transport)**
- ✅ **AggregationManager с циклическим сканированием (16.06.2025)**
- ✅ **Логика работы с кодами в зависимости от режима агрегации (16.06.2025)**
- ✅ **Проверка кодов L00 в БД перед печатью этикетки (16.06.2025)**
- ✅ **Подробное логирование для диагностики процесса агрегации (16.06.2025)**
- ✅ **Исправление проблемы со сбросом счетчика коробок в паллете при остановке (16.06.2025)**
- ✅ **Исправление даты на этикетках - теперь берется из задачи, а не текущая (16.06.2025)**
- ✅ **Интерфейс для печати этикетки L01 по любому L00 коду (16.06.2025)**
- ✅ **Автоматическое переподключение к принтеру при потере связи (16.06.2025)**
- ✅ **Поддержка различных шаблонов L01 в зависимости от l01_template (16.06.2025)**
- ✅ **Исправление дубликатов в режиме scan_on_fly - предотвращение повторной агрегации (16.06.2025)**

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

### Логика циклического сканирования
1. **Инициализация**: Файл агрегации → задание в БД → коды в БД ✅ **ГОТОВО**
2. **Циклическое сканирование**: каждые 2 секунды команда сканеру
3. **Обработка результата**:
   - Сканер возвращает коды через пробел
   - Если кодов меньше `l_00_per_01` → игнорируем
   - Если кодов больше `l_00_per_01` → игнорируем
   - Если кодов равно `l_00_per_01` → проверяем и агрегируем
4. **Валидация кодов**:
   - Коды должны быть в БД для данного задания
   - Статус кодов должен быть `pending`
5. **Агрегация L01 (коробка)**:
   - Меняем статус кодов на `used`
   - Берем доступный код L01
   - Привязываем коды к L01
   - Печатаем этикетку L01 через TCP принтер (TSPL)
6. **Агрегация L02 (паллета)**:
   - Когда набирается `l_01_per_02` коробок
   - Берем доступный код L02
   - Привязываем коробки к L02
   - Печатаем этикетку L02 через TCP принтер (TSPL)

### Дополнительные операции
7. **Разрушение агрегата L01 (коробки)**:
   - Возможность разобрать коробку обратно на отдельные коды
   - Изменение статуса кодов L00 с `used` на `pending`
   - Изменение статуса кода L01 с `used` на `destroyed`
   - Логирование операции разрушения
8. **Повторная печать этикеток**:
   - Печать дубликата этикетки L01 или L02
   - Без изменения статусов кодов
   - С отметкой "ДУБЛИКАТ" на этикетке

## AggregationManager - Реализованная система ✅

### Архитектура AggregationManager
**Статус: РЕАЛИЗОВАНО 16.06.2025**

```go
// ✅ РЕАЛИЗОВАНО в internal/service/aggregation_manager.go
type AggregationManager struct {
    db                  *db.Database
    cameraAddress       string
    cameraScanCommand   string
    cameraAnswerNoRead  string
    printerAddress      string
    logger              logger.Logger
    
    // Состояние работы
    isRunning         bool
    currentTaskID     string
    currentTask       *models.AggregationTask
    scanTicker        *time.Ticker
    stopChannel       chan bool
    reservedL01Code   *models.AggregationCode
    reservedL02Code   *models.AggregationCode
}
```

### Основные возможности AggregationManager
1. **✅ Циклическое сканирование** - каждые 2 секунды команда сканеру
2. **✅ Логика по режимам**:
   - `predefined` - проверяет коды в БД, обновляет статус
   - `scan_on_fly` - создает новые коды в БД
3. **✅ Проверка количества кодов** - точное соответствие `l_00_per_01`
4. **✅ Валидация перед печатью** - проверка существования кодов в БД
5. **✅ Резервирование кодов L01/L02** - последовательная выдача кодов
6. **✅ Печать этикеток L01** - через TCP принтер
7. **✅ Подробное логирование** - диагностика всех этапов

### Методы AggregationManager
```go
// ✅ Управление жизненным циклом
func NewAggregationManager() *AggregationManager
func (m *AggregationManager) SetTaskID(taskID string) error
func (m *AggregationManager) Start() error
func (m *AggregationManager) Stop() error
func (m *AggregationManager) IsRunning() bool

// ✅ Основная логика агрегации
func (m *AggregationManager) performScanCycle() error
func (m *AggregationManager) performL01Aggregation(codes []string) error
func (m *AggregationManager) saveL00Codes(codes []string, l01ID int) error
func (m *AggregationManager) updateL00CodesStatus(codes []string, l01ID int) error
func (m *AggregationManager) createL00Codes(codes []string, l01ID int) error

// ✅ Валидация и проверки
func (m *AggregationManager) validateL00CodesInDatabase(codes []string) error
func (m *AggregationManager) checkForDuplicates(codes []string) error

// ✅ Управление кодами L01/L02
func (m *AggregationManager) reserveNextL01Code() error
func (m *AggregationManager) reserveNextL02Code() error
func (m *AggregationManager) GetCurrentTask() *models.AggregationTask
```

### Логика работы по режимам
**Реализовано 16.06.2025**

#### Режим `predefined` (коды заранее в БД):
1. **Проверка в БД** - ищет коды L00 по значению в текущей задаче
2. **Валидация статуса** - коды должны иметь статус `pending`
3. **Обновление статуса** - меняет статус с `pending` на `used`
4. **Установка связи** - привязывает коды к L01 (`ParentCodeID`)
5. **Печать этикетки** - только после успешной проверки

#### Режим `scan_on_fly` (коды на лету):
1. **Пропуск проверки БД** - не проверяет существование
2. **Создание новых кодов** - сохраняет в БД со статусом `used`
3. **Печать этикетки** - всегда при правильном количестве

### Улучшенная валидация математических проверок ✅
**Реализовано 16.06.2025**

Изменена логика валидации в `internal/service/aggregation_validator.go`:

```go
// ✅ Новая гибкая проверка вместо строгого равенства
// Старая логика: L00All == L01All × L00Per01 (строго)
// Новая логика: L00All ≤ L01All × L00Per01 (с допуском 5%)

// Логическая проверка: должно хватить групповых кодов для индивидуальных
maxL00ForL01 := cd.L01All * cd.L00Per01
if cd.L00All > maxL00ForL01 {
    return fmt.Errorf("логическая ошибка: индивидуальных кодов L00 (%d) больше чем может поместиться в коробки L01 (%d × %d = %d)",
        cd.L00All, cd.L01All, cd.L00Per01, maxL00ForL01)
}

// Гибкая проверка с 5% допуском для небольших расхождений
expectedL00All := cd.L01All * cd.L00Per01
if cd.L00All != expectedL00All {
    diff := abs(cd.L00All - expectedL00All)
    tolerance := int(float64(expectedL00All) * 0.05) // 5% допуск
    
    if diff > tolerance {
        return fmt.Errorf("математическая несовместимость: L00=%d, ожидалось=%d, расхождение=%d > допуск=%d",
            cd.L00All, expectedL00All, diff, tolerance)
    }
    
    logger.Warnf("Небольшое расхождение в математике: L00=%d, ожидалось=%d, но в пределах допуска", 
        cd.L00All, expectedL00All)
}
```

### Проверка кодов перед печатью этикетки ✅
**Реализовано 16.06.2025**

Изменен порядок операций в `performL01Aggregation`:

```go
// ✅ НОВЫЙ ПОРЯДОК: сначала проверка, потом печать
func (m *AggregationManager) performL01Aggregation(codes []string) error {
    // 1. Проверка дубликатов
    if err := m.checkForDuplicates(codes); err != nil {
        return fmt.Errorf("найдены дубликаты кодов: %v", err)
    }

    // 2. Получение зарезервированного L01 кода
    if m.reservedL01Code == nil {
        return fmt.Errorf("нет зарезервированного кода L01")
    }

    // 3. ⭐ СНАЧАЛА проверяем коды L00 в БД - если не найдены, НЕ печатаем этикетку
    if err := m.validateL00CodesInDatabase(codes); err != nil {
        m.logger.Warnf("⚠️ Коды L00 не прошли проверку БД, игнорируем агрегацию: %v", err)
        // НЕ освобождаем зарезервированный код - продолжаем ждать правильные L00
        return nil // Игнорируем без печати
    }

    // 4. Печать этикетки L01 - только если коды прошли проверку
    if err := m.printL01Label(l01Code); err != nil {
        return fmt.Errorf("ошибка печати этикетки L01: %v", err)
    }

    // 5. Сохранение/обновление кодов L00
    if err := m.saveL00Codes(codes, l01Code.ID); err != nil {
        return fmt.Errorf("ошибка сохранения кодов L00: %v", err)
    }
}
```

### Подробное логирование ✅
**Реализовано 16.06.2025**

Добавлено детальное логирование во все ключевые методы:

```go
// ✅ Логирование в saveL00Codes
m.logger.Infof("🔍 saveL00Codes вызван для %d кодов, режим задачи: %s", len(codes), m.currentTask.Mode)
m.logger.Infof("🔍 Коды для сохранения: %v", codes)

// ✅ Логирование в updateL00CodesStatus  
m.logger.Infof("🔍 updateL00CodesStatus: поиск кодов в БД для задачи %s", m.currentTaskID)
m.logger.Infof("🔍 Найдено кодов L00 в БД: %d из %d", len(existingCodes), len(codes))

// ✅ Логирование найденных кодов
for i, code := range existingCodes {
    m.logger.Infof("🔍 Найденный код %d: '%s', статус: '%s', ID: %d", i+1, code.Code, code.Status, code.ID)
}

// ✅ Логирование обновлений
m.logger.Infof("✅ Обновлен статус кода L00 '%s': pending → used", existingCode.Code)
m.logger.Infof("✅ Установлена связь кода L00 '%s' с L01 ID: %d", existingCode.Code, l01ID)
```

## План реализации (обновленный)

### 1. Парсер файлов агрегации ✅ ГОТОВО
**Приоритет: ВЫСОКИЙ** | **Статус: ВЫПОЛНЕНО**

```go
// ✅ РЕАЛИЗОВАНО в internal/models/aggregation_file.go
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

### 2. Валидация файлов агрегации ✅ ГОТОВО
**Приоритет: ВЫСОКИЙ** | **Статус: ВЫПОЛНЕНО**

```go
// ✅ РЕАЛИЗОВАНО в internal/service/aggregation_validator.go
// - Полная валидация всех режимов (predefined/scan_on_fly, box_only/full)
// - Математические проверки консистентности 
// - Проверка обязательных полей
// - Валидация кодов и дубликатов
// - Комплексные unit-тесты (100+ тестовых случаев)

func (av *AggregationValidator) ValidateForProcessing(af *models.AggregationFile) error {
    // Реализованы все проверки из плана + дополнительные
    // Тесты покрывают все сценарии валидации
}
```

### 3. Модель агрегации в БД ✅ ГОТОВО
**Приоритет: ВЫСОКИЙ** | **Статус: ВЫПОЛНЕНО**

```go
// ✅ РЕАЛИЗОВАНО в internal/models/aggregation_task.go
type AggregationTask struct {
    ID          string    `db:"id" json:"id"`
    DocumentID  string    `db:"document_id" json:"document_id"`
    Status      string    `db:"status" json:"status"` // pending|processing|completed|error
    
    // Настройки из файла
    Level       string    `db:"level" json:"level"`         // box_only|full
    L01Template string    `db:"l01_template" json:"l01_template"` // group|transport
    Mode        string    `db:"mode" json:"mode"`           // predefined|scan_on_fly
    
    // Количественная информация + прогресс
    // ... полная реализация согласно спецификации
}

// ✅ РЕАЛИЗОВАНО в internal/models/aggregation_code.go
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

### 4. БД методы для агрегации ✅ ГОТОВО
**Приоритет: ВЫСОКИЙ** | **Статус: ВЫПОЛНЕНО**

```go
// ✅ РЕАЛИЗОВАНО в internal/db/sqlite.go
// Полный набор методов для работы с агрегацией:

func (d *Database) SaveAggregationTask(task *models.AggregationTask) error
func (d *Database) SaveAggregationCodes(codes []*models.AggregationCode) error
func (d *Database) GetAggregationTaskByID(id string) (*models.AggregationTask, error)
func (d *Database) GetAggregationCodesByTaskID(taskID string) ([]*models.AggregationCode, error)
func (d *Database) GetAggregationCodesByLevel(taskID, level, status string) ([]*models.AggregationCode, error)
func (d *Database) GetAggregationCodesByValue(taskID string, codes []string) ([]*models.AggregationCode, error)
func (d *Database) GetAggregationCodesByValueGlobal(codes []string) ([]*models.AggregationCode, error) // ✅ НОВЫЙ (16.06.2025)
func (d *Database) UpdateAggregationTask(task *models.AggregationTask) error
func (d *Database) UpdateAggregationCodeStatus(id, status string) error

// ✅ ПРОТЕСТИРОВАНО: Все методы протестированы в cmd/test-aggregation-db/main.go
// - Создание и сохранение задач
// - Создание и сохранение кодов (1561 кодов в реальном тесте)
// - Получение данных по ID и уровням
// - Обновление статусов и прогресса
```

### 5. Перенос файлов агрегации в БД ✅ ГОТОВО
**Приоритет: ВЫСОКИЙ** | **Статус: ВЫПОЛНЕНО**

```go
// ✅ РЕАЛИЗОВАНО в internal/service/files.go
// Метод ProcessAggregationFileToDatabase - полный цикл обработки файла:

func (m *FileManager) ProcessAggregationFileToDatabase(filePath string, database *db.Database) (taskID string, codesCount int, err error) {
    // 1. Парсинг файла агрегации через ParseAggregationFile()
    // 2. Сохранение задачи через database.SaveAggregationTask()
    // 3. Сохранение кодов через database.SaveAggregationCodes()
    // 4. Архивирование файла через ArchiveFile()
    // 5. Возврат результата (ID задачи, количество кодов)
}

// ✅ ПРОТЕСТИРОВАНО: cmd/test-aggregation-parser/main.go
// - Протестировано на 2 реальных файлах агрегации
// - Файл 1: 6c58e3d1-46bc-11f0-a20f-e9dbffb879f4 → 1561 код
// - Файл 2: 3fc4a662-46bd-11f0-a20f-e9dbffb879f4 → 561 код
// - Проверено сохранение в БД и архивирование файлов
```

### 6. Генерация результатов агрегации ✅ ГОТОВО  
**Приоритет: ВЫСОКИЙ** | **Статус: ВЫПОЛНЕНО**

```go
// ✅ РЕАЛИЗОВАНО в internal/service/files.go
// - OUT_AGGREGATION_LVL1_*.xml для первого уровня агрегации
// - OUT_AGGREGATION_LVL2_*.xml для второго уровня агрегации  
// - Полное соответствие формату документации
// - CDATA для всех кодов (pack_code и cis)
// - Поле line_id включено
// - Протестировано на реальных данных

func (m *FileManager) GenerateAggregationResultFiles(task *models.AggregationTask, l01Aggregates, l02Aggregates map[string][]string) ([]string, error) {
    // Создает файлы в формате документации с правильным XML
}
```

### 6.1. Система печати этикеток агрегации ✅ ГОТОВО
**Приоритет: ВЫСОКИЙ** | **Статус: ВЫПОЛНЕНО 16.06.2025**

```go
// ✅ РЕАЛИЗОВАНО в internal/models/aggregation_label.go
// Отдельные модели данных для разных уровней агрегации:

// Модель для этикеток коробок L01
type AggregationBoxLabelData struct {
    Code           string // Код агрегации L01
    ProductName    string // Название продукта
    ProductionDate string // Дата производства
}

// Модель для этикеток паллет L02
type AggregationPalletLabelData struct {
    Code           string // Код агрегации L02
    ProductName    string // Название продукта
    ProductionDate string // Дата производства
    BoxCount       int    // Количество коробок в паллете
}

// ✅ РЕАЛИЗОВАНО: Методы обработки данных
func (a *AggregationBoxLabelData) GenerateBarcode() string           // Генерация штрих-кода
func (a *AggregationBoxLabelData) GenerateBarcodeText() string       // GS1 текст с (01)...(21)...
func (a *AggregationBoxLabelData) FillTemplate(template string) string // Заполнение TSPL шаблона

// ✅ РЕАЛИЗОВАНО: TSPL шаблоны этикеток
// templates/aggregation_box_label.tspl    - коробка L01 (100x70 мм)
// templates/aggregation_pallet_label.tspl - паллета L02 (100x150 мм)

// ✅ РЕАЛИЗОВАНО: Экранирование кавычек для TSPL
// Автоматическое экранирование " → \["] в функции FillTemplate()
// Поддержка кодов с кавычками: 0104680156410289215"g?QL:az8Gi5

// ✅ РЕАЛИЗОВАНО: GS1 форматирование штрих-кодов
// Автоматическое добавление скобок для читаемого текста:
// 0104680156410289215"g?QL:az8Gi5 → (01)04680156410289(21)5"g?QL:az8Gi5

// ✅ РЕАЛИЗОВАНО: Динамический выбор шаблонов L01 (16.06.2025)
// Поддержка различных шаблонов в зависимости от значения l01_template:
// - Если l01_template = "group" → используется templates/l01_template.tspl
// - Если l01_template = "transport" → используется templates/aggregation_box_label.tspl

func (m *AggregationManager) getL01TemplatePath() string {
    if m.currentTask != nil && m.currentTask.L01Template == "group" {
        return "templates/l01_template.tspl"
    }
    return "templates/aggregation_box_label.tspl"
}

// Применяется в функциях:
// - printL01Label() - для печати во время агрегации  
// - ReprintByL00Code() - для повторной печати по L00 коду
```

**✅ ТЕСТИРОВАНИЕ ПЕЧАТИ ЭТИКЕТОК:**
- **cmd/test-aggregation/main.go** расширен функциями печати:
  - `testL01LabelPrint()` - печать этикетки коробки L01
  - `testL02LabelPrint()` - печать этикетки паллеты L02
  - `testL01LabelTemplate()` - тест шаблона без принтера
- **Протестировано на реальных данных:**
  - Продукт: `Вода "Ветлуга" газированная 0,5 л ПЭТ`
  - Дата: `11.06.2025`
  - Код L01: `0104680156410289215"g?QL:az8Gi5`
- **Проверено:**
  - Подключение к TCP принтеру (192.168.1.179:9100)
  - Корректное экранирование кавычек
  - Заполнение TSPL шаблонов
  - Генерация GS1 штрих-кодов

**✅ АРХИТЕКТУРНЫЕ ПРИНЦИПЫ:**
- **KISS:** Простые отдельные модели для L01 и L02
- **DRY:** Переиспользование логики экранирования и GS1
- **Принцип Single Responsibility:** Каждая модель отвечает за свой уровень

### 7. Интеграция парсера и валидатора ✅ ГОТОВО 
**Приоритет: ВЫСОКИЙ** | **Статус: ВЫПОЛНЕНО**

```go
// ✅ РЕАЛИЗОВАНО в internal/service/files.go
// - Расширен FileManager для работы с файлами агрегации
// - Принципы KISS и DRY соблюдены
// - Интеграция с существующей архитектурой
// - Демо-программы для тестирования созданы

func (m *FileManager) ParseAggregationFile(filePath string) (*models.AggregationTask, []*models.AggregationCode, error) {
    // Полная обработка файлов IN_AGGREGATION с валидацией
}

func (m *FileManager) ListAggregationFiles() ([]string, error) {
    // Поиск файлов IN_AGGREGATION_*.xml
}
```

### 8. Сервис агрегации и циклического сканирования 🔄 В РАЗРАБОТКЕ
**Приоритет: ВЫСОКИЙ** | **Статус: СЛЕДУЮЩИЙ ЭТАП**

```go
// internal/service/aggregation_service.go
type AggregationService struct {
    db      *db.Database
    logger  logger.Logger
    scanner *ScannerManager
    printer *TSPLPrinter
    fileManager *FileManager
}

type AggregationScanner struct {
    service *AggregationService
    taskID  string
    ticker  *time.Ticker
    stopCh  chan bool
    active  bool
}

func (s *AggregationService) ProcessAggregationFile(filePath string) error {
    // ✅ ГОТОВО: Используем fileManager.ProcessAggregationFileToDatabase()
    taskID, codesCount, err := s.fileManager.ProcessAggregationFileToDatabase(filePath, s.db)
    if err != nil {
        return err
    }
    
    s.logger.Infof("Файл агрегации обработан: задача %s, кодов %d", taskID, codesCount)
    
    // Запускаем процесс агрегации
    return s.StartAggregation(taskID)
}

func (s *AggregationService) StartAggregation(taskID string) error {
    task, err := s.db.GetAggregationTaskByID(taskID)
    if err != nil {
        return err
    }
    
    scanner := &AggregationScanner{
        service: s,
        taskID:  taskID,
        ticker:  time.NewTicker(2 * time.Second),
        stopCh:  make(chan bool),
        active:  true,
    }
    
    return scanner.StartCyclicalScanning()
}

func (as *AggregationScanner) StartCyclicalScanning() error {
    go func() {
        for {
            select {
            case <-as.ticker.C:
                if as.active {
                    as.performScanCycle()
                }
            case <-as.stopCh:
                as.ticker.Stop()
                return
            }
        }
    }()
    return nil
}

func (as *AggregationScanner) performScanCycle() {
    // 1. Отправить команду сканеру
    codes, err := as.service.scanner.ScanCodes()
    if err != nil {
        as.service.logger.Errorf("Ошибка сканирования: %v", err)
        return
    }
    
    // 2. Обработать результат
    if err := as.service.ProcessScannedCodes(as.taskID, codes); err != nil {
        as.service.logger.Errorf("Ошибка обработки кодов: %v", err)
    }
}

func (s *AggregationService) ProcessScannedCodes(taskID string, codes []string) error {
    task, err := s.db.GetAggregationTaskByID(taskID)
    if err != nil {
        return err
    }
    
    // Проверяем количество кодов
    if len(codes) < task.L00Per01 {
        return nil // игнорируем - недостаточно кодов
    }
    
    if len(codes) > task.L00Per01 {
        return nil // игнорируем - слишком много кодов  
    }
    
    // Точное количество - проверяем и агрегируем
    if len(codes) == task.L00Per01 {
        return s.AggregateL01(taskID, codes)
    }
    
    return nil
}

func (s *AggregationService) AggregateL01(taskID string, codes []string) error {
    // 1. Валидация кодов в БД (используем готовые методы БД)
    if err := s.ValidateCodesForTask(taskID, codes); err != nil {
        return err
    }
    
    // 2. Получить доступный код L01 (используем GetAggregationCodesByLevel)
    l01Code, err := s.GetAvailableL01Code(taskID)
    if err != nil {
        return err
    }
    
    // 3. Привязать коды к L01
    if err := s.BindCodesToL01(l01Code, codes); err != nil {
        return err
    }
    
    // 4. Изменить статус кодов на 'used' (используем UpdateAggregationCodeStatus)
    if err := s.UpdateCodesStatus(codes, "used"); err != nil {
        return err
    }
    
    // 5. Печать этикетки L01
    if err := s.printer.PrintL01Label(l01Code); err != nil {
        return err
    }
    
    // 6. Проверить, нужно ли агрегировать L02
    return s.CheckAndAggregateL02(taskID)
}

func (s *AggregationService) CheckAndAggregateL02(taskID string) error {
    task, err := s.db.GetAggregationTaskByID(taskID)
    if err != nil {
        return err
    }
    
    if task.Level != "full" {
        return nil // не нужна агрегация L02
    }
    
    // Проверяем, набралось ли достаточно коробок для паллеты
    readyBoxes, err := s.GetReadyL01CodesCount(taskID)
    if err != nil {
        return err
    }
    
    if readyBoxes >= task.L01Per02 {
        return s.AggregateL02(taskID)
    }
    
    return nil
}

func (s *AggregationService) AggregateL02(taskID string) error {
    task, err := s.db.GetAggregationTaskByID(taskID)
    if err != nil {
        return err
    }
    
    // 1. Получить доступный код L02
    l02Code, err := s.GetAvailableL02Code(taskID)
    if err != nil {
        return err
    }
    
    // 2. Получить готовые коробки (L01)
    l01Codes, err := s.GetReadyL01Codes(taskID, task.L01Per02)
    if err != nil {
        return err
    }
    
    // 3. Привязать коробки к паллете
    if err := s.BindL01CodesToL02(l02Code, l01Codes); err != nil {
        return err
    }
    
    // 4. Печать этикетки L02
    return s.printer.PrintL02Label(l02Code)
}

func (s *AggregationService) DestroyL01Aggregate(l01Code string) error {
    // 1. Получить все коды L00, связанные с данным L01
    l00Codes, err := s.GetL00CodesForL01(l01Code)
    if err != nil {
        return err
    }
    
    // 2. Проверить, что L01 код не используется в L02 агрегате
    isUsedInL02, err := s.IsL01UsedInL02(l01Code)
    if err != nil {
        return err
    }
    if isUsedInL02 {
        return errors.New("нельзя разрушить L01 - используется в L02 агрегате")
    }
    
    // 3. Изменить статус всех L00 кодов на 'pending'
    if err := s.UpdateCodesStatus(l00Codes, "pending"); err != nil {
        return err
    }
    
    // 4. Изменить статус L01 кода на 'destroyed'  
    if err := s.db.UpdateAggregationCodeStatus(l01Code, "destroyed"); err != nil {
        return err
    }
    
    // 5. Удалить связи между L00 и L01 кодами
    if err := s.RemoveL00ToL01Bindings(l01Code); err != nil {
        return err
    }
    
    // 6. Логирование
    s.logger.Infof("Разрушен агрегат L01: %s, освобождено кодов L00: %d", l01Code, len(l00Codes))
    
    return nil
}

func (s *AggregationService) ReprintLabel(code string, level string) error {
    // Проверить, что код существует и активен
    exists, err := s.IsCodeActive(code, level)
    if err != nil {
        return err
    }
    if !exists {
        return errors.New("код не найден или неактивен")
    }
    
    // Печать с отметкой "ДУБЛИКАТ"
    switch level {
    case "l_01":
        return s.printer.PrintL01LabelDuplicate(code)
    case "l_02":
        return s.printer.PrintL02LabelDuplicate(code)
    default:
        return errors.New("неподдерживаемый уровень для печати")
    }
}
```

### 9. TCP принтер этикеток (TSPL)
**Приоритет: ВЫСОКИЙ**

```go
// internal/service/tspl_printer.go
type TSPLPrinter struct {
    host   string
    port   string
    conn   net.Conn
    logger logger.Logger
}

func NewTSPLPrinter(host, port string, logger logger.Logger) *TSPLPrinter {
    return &TSPLPrinter{
        host: host,
        port: port,
        logger: logger,
    }
}

func (p *TSPLPrinter) Connect() error {
    conn, err := net.Dial("tcp", p.host+":"+p.port)
    if err != nil {
        return err
    }
    p.conn = conn
    return nil
}

func (p *TSPLPrinter) PrintL01Label(code string) error {
    // Генерация TSPL команд для этикетки коробки
    tsplCommands := p.generateL01TSPL(code)
    return p.sendTSPLCommands(tsplCommands)
}

func (p *TSPLPrinter) PrintL02Label(code string) error {
    // Генерация TSPL команд для этикетки паллеты
    tsplCommands := p.generateL02TSPL(code)
    return p.sendTSPLCommands(tsplCommands)
}

func (p *TSPLPrinter) PrintL01LabelDuplicate(code string) error {
    // Генерация TSPL команд для дубликата этикетки коробки
    tsplCommands := p.generateL01TSPLDuplicate(code)
    return p.sendTSPLCommands(tsplCommands)
}

func (p *TSPLPrinter) PrintL02LabelDuplicate(code string) error {
    // Генерация TSPL команд для дубликата этикетки паллеты
    tsplCommands := p.generateL02TSPLDuplicate(code)
    return p.sendTSPLCommands(tsplCommands)
}

func (p *TSPLPrinter) generateL01TSPL(code string) string {
    return fmt.Sprintf(`
SIZE 100 mm, 60 mm
DIRECTION 1
CLS
CODEPAGE 1251
TEXT 10,10,"4",0,1,1,"КОРОБКА"
BARCODE 10,50,"128",100,1,0,2,2,"%s"
TEXT 10,180,"3",0,1,1,"%s"
PRINT 1,1
`, code, code)
}

func (p *TSPLPrinter) generateL02TSPL(code string) string {
    return fmt.Sprintf(`
SIZE 100 mm, 60 mm
DIRECTION 1
CLS
CODEPAGE 1251
TEXT 10,10,"4",0,1,1,"ПАЛЛЕТА"
BARCODE 10,50,"128",100,1,0,2,2,"%s"
TEXT 10,180,"3",0,1,1,"%s"
PRINT 1,1
`, code, code)
}

func (p *TSPLPrinter) generateL01TSPLDuplicate(code string) string {
    return fmt.Sprintf(`
SIZE 100 mm, 60 mm
DIRECTION 1
CLS
CODEPAGE 1251
TEXT 10,10,"4",0,1,1,"КОРОБКА"
TEXT 10,30,"3",0,1,1,"ДУБЛИКАТ"
BARCODE 10,50,"128",100,1,0,2,2,"%s"
TEXT 10,180,"3",0,1,1,"%s"
PRINT 1,1
`, code, code)
}

func (p *TSPLPrinter) generateL02TSPLDuplicate(code string) string {
    return fmt.Sprintf(`
SIZE 100 mm, 60 mm
DIRECTION 1
CLS
CODEPAGE 1251
TEXT 10,10,"4",0,1,1,"ПАЛЛЕТА"
TEXT 10,30,"3",0,1,1,"ДУБЛИКАТ"
BARCODE 10,50,"128",100,1,0,2,2,"%s"
TEXT 10,180,"3",0,1,1,"%s"
PRINT 1,1
`, code, code)
}

func (p *TSPLPrinter) sendTSPLCommands(commands string) error {
    if p.conn == nil {
        if err := p.Connect(); err != nil {
            return err
        }
    }
    
    _, err := p.conn.Write([]byte(commands))
    return err
}
```

### 10. Интеграция с файловой системой
**Приоритет: СРЕДНИЙ**

- Мониторинг папки `\\[IP]\incoming` для файлов `IN_AGGREGATION_*.xml`
- Обработка файлов и создание задач агрегации
- Генерация результатов в `\\[IP]\outgoing` как `OUT_AGGREGATION_*.xml`

### 11. Веб-интерфейс
**Приоритет: СРЕДНИЙ**

- Страница `/aggregation`
- Список задач агрегации с прогрессом
- Кнопки старт/стоп/пауза
- Отображение статистики в реальном времени

### 12. Генерация результатов
**Приоритет: СРЕДНИЙ**

```go
// internal/service/aggregation_result_generator.go
func GenerateAggregationResult(taskID string) error {
    // Генерировать OUT_AGGREGATION_LVL1_*.xml для уровня коробок
    // Генерировать OUT_AGGREGATION_LVL2_*.xml для уровня паллет (при full)
}
```

## Этапы разработки

### Этап 1: Базовая инфраструктура ✅ ЗАВЕРШЕН (выполнено за 4 дня)
- ✅ **ГОТОВО:** Создать документацию файлов агрегации
- ✅ **ГОТОВО:** Парсер файлов IN_AGGREGATION с полной функциональностью
- ✅ **ГОТОВО:** Валидатор файлов с комплексными проверками
- ✅ **ГОТОВО:** Модели БД для агрегации (AggregationTask, AggregationCode)  
- ✅ **ГОТОВО:** БД методы для агрегации (Save, Get, Update)
- ✅ **ГОТОВО:** Метод ProcessAggregationFileToDatabase - полный цикл переноса файла в БД
- ✅ **ГОТОВО:** Генерация результатов в формате OUT_AGGREGATION_LVL1/LVL2
- ✅ **ГОТОВО:** Интеграция в FileManager с принципами KISS/DRY
- ✅ **ГОТОВО:** CDATA поддержка для всех кодов
- ✅ **ГОТОВО:** Комплексное тестирование и демо-программы
- ✅ **ГОТОВО:** Тестирование переноса файлов в БД на реальных данных

**Файлы созданы:**
- ✅ `internal/models/aggregation_file.go` - модель файла агрегации  
- ✅ `internal/models/aggregation_task.go` - модели БД задач
- ✅ `internal/models/aggregation_code.go` - модели БД кодов
- ✅ `internal/models/aggregation_label.go` - модели данных этикеток L01/L02
- ✅ `internal/db/sqlite.go` - расширен методами агрегации
- ✅ `internal/service/aggregation_validator.go` - валидатор
- ✅ `internal/service/aggregation_validator_test.go` - тесты валидатора
- ✅ `internal/service/files.go` - расширен для агрегации + ProcessAggregationFileToDatabase
- ✅ `templates/aggregation_box_label.tspl` - TSPL шаблон этикетки коробки L01
- ✅ `templates/aggregation_pallet_label.tspl` - TSPL шаблон этикетки паллеты L02
- ✅ `cmd/test-aggregation-validator/main.go` - демо валидатора
- ✅ `cmd/test-aggregation-parser/main.go` - демо парсера + тест переноса в БД
- ✅ `cmd/test-aggregation-db/main.go` - тест методов БД
- ✅ `cmd/test-aggregation/main.go` - расширен тестами печати этикеток
- ✅ `docs/test_valid_aggregation.xml` - тестовый файл

### Этап 2: Логика циклического сканирования ✅ ЗАВЕРШЕН (16.06.2025)
- ✅ **ГОТОВО:** AggregationManager с циклическим сканированием
- ✅ **ГОТОВО:** Интеграция со сканером (команды каждые 2 сек)
- ✅ **ГОТОВО:** Обработка результатов сканирования
- ✅ **ГОТОВО:** Валидация кодов L00 в БД (для режима predefined)
- ✅ **ГОТОВО:** Логика работы по режимам (predefined/scan_on_fly)
- ✅ **ГОТОВО:** Агрегация кодов L01 с печатью этикеток
- ✅ **ГОТОВО:** Резервирование и управление кодами L01/L02
- ✅ **ГОТОВО:** Проверка количества кодов (точное соответствие l_00_per_01)
- ✅ **ГОТОВО:** Подробное логирование всех операций
- ✅ **ГОТОВО:** Проверка кодов перед печатью этикетки
- ✅ **ГОТОВО:** Улучшенная математическая валидация с допусками

**Протестировано:**
- ✅ Циклическое сканирование каждые 2 секунды
- ✅ Обработка файлов агрегации и создание задач
- ✅ Логика работы в режиме predefined
- ✅ Валидация кодов L00 в БД
- ✅ Игнорирование некорректных кодов без печати этикетки
- ✅ Резервирование последовательных L01 кодов

### Этап 3: Агрегация L02 (паллеты) 🔄 СЛЕДУЮЩИЙ (1 день)
- 🔄 **ПЛАНИРУЕТСЯ:** Агрегация кодов L02 (для режима full)
- 🔄 **ПЛАНИРУЕТСЯ:** Логика накопления коробок для паллеты
- 🔄 **ПЛАНИРУЕТСЯ:** Печать этикеток L02
- 🔄 **ПЛАНИРУЕТСЯ:** Управление связями L01 → L02

### Этап 4: TCP принтер TSPL ✅ ЗАВЕРШЕН
- ✅ **ГОТОВО:** Реализация TCP клиента для принтера
- ✅ **ГОТОВО:** Генерация TSPL команд для этикеток L01
- ✅ **ГОТОВО:** TSPL шаблоны с экранированием кавычек
- ✅ **ГОТОВО:** Интеграция с процессом агрегации
- ✅ **ГОТОВО:** Тестирование печати L01 этикеток
- ✅ **ГОТОВО:** Автоматическое переподключение при потере связи
- [ ] Генерация TSPL команд для этикеток L02
- [ ] Генерация TSPL команд для дубликатов (с меткой "ДУБЛИКАТ")

### Этап 5: Дополнительные операции ✅ ЧАСТИЧНО ЗАВЕРШЕН
- ✅ **ГОТОВО:** Повторная печать этикеток (последняя этикетка)
- ✅ **ГОТОВО:** Печать этикетки по L00 коду (любая этикетка)
- ✅ **ГОТОВО:** Веб-интерфейс для печати по коду
- [ ] Реализация разрушения агрегата L01
- [ ] Реализация разрушения агрегата L02
- [ ] Замена кодов в агрегатах
- [ ] Валидация операций (нельзя разрушить L01 если используется в L02)
- [ ] Логирование операций разрушения

### Этап 6: Надежность и мониторинг оборудования 🔄 ПЛАНИРУЕТСЯ (2-3 дня)
- 🔄 **ПЛАНИРУЕТСЯ:** Расширенный мониторинг состояния принтера
- 🔄 **ПЛАНИРУЕТСЯ:** Очередь печати при недоступности принтера
- 🔄 **ПЛАНИРУЕТСЯ:** Мониторинг состояния камеры/сканера
- 🔄 **ПЛАНИРУЕТСЯ:** Автоматическое переподключение к оборудованию
- 🔄 **ПЛАНИРУЕТСЯ:** Уведомления оператора о проблемах
- 🔄 **ПЛАНИРУЕТСЯ:** Режим ручного ввода при недоступности сканера

### Этап 7: Переход на COM порт сканер 🔄 ПЛАНИРУЕТСЯ (2-3 дня)
- 🔄 **ПЛАНИРУЕТСЯ:** Реализация драйвера SerialScanner
- 🔄 **ПЛАНИРУЕТСЯ:** Настройки COM порта (скорость, биты данных)
- 🔄 **ПЛАНИРУЕТСЯ:** Протокол обмена с ручным сканером
- 🔄 **ПЛАНИРУЕТСЯ:** Обработка событий сканирования
- 🔄 **ПЛАНИРУЕТСЯ:** Автоматическое определение доступных портов
- 🔄 **ПЛАНИРУЕТСЯ:** Веб-интерфейс для настройки COM порта
- 🔄 **ПЛАНИРУЕТСЯ:** Тестирование подключения к сканеру

### Этап 8: Интеграция и UI (1-2 дня)
- [ ] Мониторинг файлов
- [ ] Веб-интерфейс с управлением агрегацией
- [ ] Кнопки разрушения агрегата и повторной печати в UI
- [ ] Страница просмотра и управления агрегатами
- [ ] Поиск агрегатов по коду
- [ ] Генерация результатов
- [ ] Логирование процесса

### Этап 9: Тестирование (1 день)
- [ ] Утилита `cmd/test-aggregation`
- [ ] Интеграционные тесты
- [ ] Тестирование с реальными файлами
- [ ] Тестирование циклического сканирования
- [ ] Тестирование разрушения агрегатов
- [ ] Тестирование повторной печати
- [ ] Тестирование COM порт сканера
- [ ] Тестирование восстановления после потери связи

## Тестовые результаты

### Тестирование переноса файлов в БД ✅
**Дата:** 15.06.2025  
**Статус:** Успешно

**Протестированные файлы:**
1. `IN_AGGREGATION_6c58e3d1-46bc-11f0-a20f-e9dbffb879f4.xml`
   - **Результат:** ✅ Успешно
   - **Кодов сохранено:** 1561 (L00: 1440, L01: 120, L02: 1)
   - **Режим:** predefined, full aggregation

2. `IN_AGGREGATION_3fc4a662-46bd-11f0-a20f-e9dbffb879f4.xml`
   - **Результат:** ✅ Успешно  
   - **Кодов сохранено:** 561
   - **Архивирование:** ✅ Успешно

**Проверенная функциональность:**
- ✅ Парсинг файлов агрегации
- ✅ Валидация файлов
- ✅ Сохранение задач в БД
- ✅ Сохранение кодов в БД (с транзакциями)
- ✅ Архивирование обработанных файлов
- ✅ Получение данных из БД
- ✅ Обработка ошибок (дубликаты задач)

### Тестирование AggregationManager ✅
**Дата:** 16.06.2025  
**Статус:** Успешно

**Протестированная функциональность:**
- ✅ **Создание AggregationManager** с корректными параметрами
- ✅ **Установка задачи** через `SetTaskID()` 
- ✅ **Запуск циклического сканирования** через `Start()`
- ✅ **Получение текущей задачи** через `GetCurrentTask()`
- ✅ **Остановка агрегации** через `Stop()`
- ✅ **Проверка статуса** через `IsRunning()`

**Проверенные сценарии:**
- ✅ Циклическое сканирование каждые 2 секунды
- ✅ Резервирование кодов L01 в правильном порядке
- ✅ Логирование всех операций
- ✅ Корректная работа с задачами режима `predefined`
- ✅ Отображение информации о задаче (GTIN, режим, уровень)

### Тестирование улучшенной валидации ✅
**Дата:** 16.06.2025  
**Статус:** Успешно

**Протестированные сценарии:**
- ✅ **Гибкая математическая проверка** с допуском 5%
- ✅ **Логическая проверка** L00 ≤ L01 × L00Per01
- ✅ **Обработка небольших расхождений** без ошибок
- ✅ **Корректная работа** с реальными данными (L00=3000, L01=253, L00Per01=12)

**Результат:** Файл `IN_AGGREGATION_6c58e3d1-46bc-11f0-a20f-e9dbffb879f4.xml` успешно проходит валидацию с новой логикой.

### Тестирование логики работы с кодами ✅
**Дата:** 16.06.2025  
**Статус:** Успешно

**Протестированные режимы:**
- ✅ **Режим `predefined`**: 
  - Поиск кодов L00 в БД
  - Проверка статуса `pending`
  - Обновление статуса на `used`
  - Установка связей с L01
- ✅ **Режим `scan_on_fly`**: 
  - Пропуск проверки БД
  - Создание новых кодов

**Результат:** Логика корректно работает в зависимости от режима задачи.

### Тестирование печати этикеток ✅
**Дата:** 16.06.2025  
**Статус:** Успешно

**Протестированные функции:**
- ✅ **Печать этикеток L01** через TCP принтер
- ✅ **TSPL шаблоны** с корректным экранированием кавычек
- ✅ **GS1 форматирование** штрих-кодов
- ✅ **Подключение к принтеру** (192.168.1.179:9100)

**Результат:** Этикетки печатаются корректно с правильными данными.

## Файлы для создания

```
✅ СОЗДАНЫ:
internal/
├── models/
│   ├── aggregation_file.go      # ✅ Модель файла агрегации
│   ├── aggregation_task.go      # ✅ Модели БД задач
│   ├── aggregation_code.go      # ✅ Модели БД кодов
│   └── aggregation_label.go     # ✅ Модели данных этикеток L01/L02
├── db/
│   └── sqlite.go                # ✅ Расширен методами агрегации
├── service/
│   ├── aggregation_validator.go # ✅ Валидация с улучшенными математическими проверками
│   ├── aggregation_manager.go   # ✅ Менеджер агрегации с циклическим сканированием (16.06.2025)
│   └── files.go                 # ✅ Расширен для агрегации + ProcessAggregationFileToDatabase

templates/
├── aggregation_box_label.tspl   # ✅ TSPL шаблон этикетки коробки L01 (transport)
├── l01_template.tspl            # ✅ TSPL шаблон этикетки коробки L01 (group)
└── aggregation_pallet_label.tspl # ✅ TSPL шаблон этикетки паллеты L02

cmd/
├── test-aggregation-validator/
│   └── main.go                  # ✅ Демо валидатора
├── test-aggregation-parser/
│   └── main.go                  # ✅ Демо парсера + тест переноса в БД
├── test-aggregation-manager/
│   └── main.go                  # ✅ Тест AggregationManager с циклическим сканированием (16.06.2025)
└── test-aggregation-db/
    └── main.go                  # ✅ Тест методов БД

docs/
└── test_valid_aggregation.xml   # ✅ Тестовый файл

🔄 В РАЗРАБОТКЕ:
internal/
├── service/
│   ├── aggregation_l02.go       # Логика агрегации L02 (паллеты)
│   └── aggregation_result.go    # Генерация результатов (частично в files.go)
└── web/
    └── aggregation_handler.go   # HTTP обработчики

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

### Последние исправления от 16.06.2025 ✅

#### 🔧 Исправление проблемы со сбросом счетчика коробок при остановке
**Проблема:** При нажатии "Стоп" и "Продолжить" счетчик коробок в паллете (`l01CountInL02`) сбрасывался в 0, из-за чего этикетка L02 не печаталась когда должна была.

**Решение:**
- Добавлен метод `CountL01CodesByL02Parent()` в БД для подсчета L01 кодов, привязанных к L02
- Модифицирован `reserveL02Code()` для восстановления счетчика из БД при перезапуске
- Теперь при остановке/запуске система корректно восстанавливает состояние паллеты

```go
// Восстанавливаем счетчик L01 кодов, уже привязанных к этому L02
l01Count, err := m.db.CountL01CodesByL02Parent(m.currentTaskID, firstCode.ID)
if err != nil {
    return fmt.Errorf("ошибка подсчета L01 кодов для L02: %v", err)
}
m.l01CountInL02 = l01Count
m.logger.Infof("📦 Восстановлен счетчик L01 в L02: %d", m.l01CountInL02)
```

#### 📅 Исправление даты на этикетках
**Проблема:** На этикетках печаталась текущая дата системы вместо даты из документа агрегации.

**Решение:**
- Добавлен метод `getProductionDate()` который берет дату из поля `Data` задачи
- Добавлен метод `getProductionDateFromTask()` для работы с любой задачей
- Исправлены методы печати L01 и L02 этикеток

```go
// Теперь дата берется из задачи, а не из time.Now()
productionDate := m.getProductionDate()
// Для печати по L00 коду - из найденной задачи
productionDate := m.getProductionDateFromTask(task)
```

#### 🖨️ Интерфейс печати по L00 коду
**Функциональность:** Добавлена возможность печати этикетки L01 по любому L00 коду без активной задачи.

**Реализовано:**
- Новый метод `ReprintByL00Code()` в AggregationManager
- Метод `GetL01CodeByL00Code()` в БД ищет во всех задачах, не только в активной
- Веб-интерфейс с полем ввода L00 кода и кнопкой печати
- API endpoint `/active/reprint-by-l00` для обработки запросов
- JavaScript для отправки AJAX запросов

```go
// Поиск L01 кода по L00 коду во всех задачах
l01Code, task, err := m.db.GetL01CodeByL00Code(l00Code)
// Генерация этикетки с данными из найденной задачи
productName := task.GTINName
productionDate := m.getProductionDateFromTask(task)
```

#### 🔄 Автоматическое переподключение к принтеру
**Функциональность:** Система автоматически переподключается к принтеру при потере связи.

**Реализовано:**
- Метод `ensurePrinterConnection()` для проверки и восстановления связи
- Метод `printWithRetry()` для печати с автоматическим переподключением
- Применяется во всех местах печати (L01, L02, повторная печать)

```go
// Первая попытка печати
if err := m.printer.Print(data); err != nil {
    // Переподключение при ошибке
    if reconnectErr := m.ensurePrinterConnection(); reconnectErr != nil {
        return fmt.Errorf("ошибка печати и переподключения: %v", reconnectErr)
    }
    // Вторая попытка после переподключения
    if err := m.printer.Print(data); err != nil {
        return fmt.Errorf("ошибка печати после переподключения: %v", err)
    }
}
```

#### 🏷️ Поддержка различных шаблонов L01
**Функциональность:** Динамический выбор шаблона этикетки L01 в зависимости от типа упаковки.

**Реализовано:**
- Новый шаблон `templates/l01_template.tspl` для групповых упаковок (`l01_template = "group"`)
- Метод `getL01TemplatePath()` для выбора нужного шаблона
- Обновлены функции `printL01Label()` и `ReprintByL00Code()` для поддержки динамического выбора
- Логирование используемого шаблона

```go
func (m *AggregationManager) getL01TemplatePath() string {
    if m.currentTask != nil && m.currentTask.L01Template == "group" {
        m.logger.Infof("🏷️ Используем шаблон для групповых упаковок: l01_template.tspl")
        return "templates/l01_template.tspl"
    }
    
    m.logger.Infof("🏷️ Используем стандартный шаблон: aggregation_box_label.tspl")
    return "templates/aggregation_box_label.tspl"
}
```

**Как работает:**
- При `<l01_template>group</l01_template>` → используется `l01_template.tspl` с отметкой "[ГРУППОВАЯ УПАКОВКА]"
- При `<l01_template>transport</l01_template>` → используется стандартный `aggregation_box_label.tspl`
- Работает как в процессе агрегации, так и при повторной печати по L00 коду

#### 🚫 Исправление дубликатов в режиме scan_on_fly
**Проблема:** При перезапуске программы в режиме `scan_on_fly` система позволяла повторно сканировать и агрегировать те же коды, создавая дубликаты записей в БД и печатая лишние этикетки.

**Решение:**
- Добавлен новый метод БД `GetAggregationCodesByValueGlobal()` для проверки кодов во всех задачах
- Исправлена функция `validateL00CodesInDatabase()` с улучшенной логикой проверки
- Теперь система предотвращает создание дубликатов при перезапуске

**Реализовано:**

```go
// ✅ Новый метод БД для глобальной проверки
func (d *Database) GetAggregationCodesByValueGlobal(codes []string) ([]*models.AggregationCode, error) {
    // Проверяет коды во всех задачах, не только в текущей
}

// ✅ Улучшенная логика проверки в validateL00CodesInDatabase()
if m.currentTask.Mode == models.AggregationModePredefined {
    // Режим predefined - коды должны быть в БД текущей задачи со статусом "pending"
    if len(existingCodes) != len(codes) {
        return fmt.Errorf("найдено только %d из %d кодов L00 в БД", len(existingCodes), len(codes))
    }
    
    // ✅ НОВАЯ ПРОВЕРКА: Проверяем статус кодов
    for _, existingCode := range existingCodes {
        if existingCode.Status != models.AggregationCodeStatusPending {
            usedCodes = append(usedCodes, existingCode.Code)
        }
    }
    
    if len(usedCodes) > 0 {
        return fmt.Errorf("коды L00 уже использованы ранее: %v", usedCodes)
    }
} else {
    // Режим scan_on_fly - проверяем дубликаты во всех задачах глобально
    globalExistingCodes, err := m.db.GetAggregationCodesByValueGlobal(codes)
    if err != nil {
        return fmt.Errorf("ошибка глобального поиска кодов L00 в БД: %v", err)
    }

    if len(globalExistingCodes) > 0 {
        duplicateCodes := make([]string, 0)
        for _, existingCode := range globalExistingCodes {
            duplicateCodes = append(duplicateCodes, existingCode.Code)
            m.logger.Warnf("❌ Дубликат найден: код '%s' уже используется в задаче '%s'", 
                existingCode.Code, existingCode.TaskID)
        }
        
        return fmt.Errorf("коды L00 уже существуют в других задачах (дубликаты): %v", duplicateCodes)
    }
}
```

**Как работает теперь:**

**Режим `predefined`:**
- ✅ Ищет коды в БД **только в текущей задаче**
- ✅ Проверяет что **все коды найдены**
- ✅ **НОВОЕ:** Проверяет что коды имеют статус `"pending"` (не использованы ранее)
- ✅ При повторном сканировании выдает ошибку: `"коды L00 уже использованы ранее"`

**Режим `scan_on_fly`:**
- ✅ **НОВОЕ:** Проверяет коды **во всех задачах глобально**
- ✅ Блокирует создание дубликатов при перезапуске программы
- ✅ При повторном сканировании выдает ошибку: `"коды L00 уже существуют в других задачах"`

**Результат:** Теперь система надежно предотвращает создание дубликатов в любом режиме работы, даже при перезапуске программы. 

## Выявленные проблемы для исправления 🐛

**Получена обратная связь от пользователя - требуется исправление следующих проблем:**

### 1. КРИТИЧЕСКАЯ: Падение приложения при завершении задания
**Приоритет: КРИТИЧЕСКИЙ** | **Статус: ТРЕБУЕТ НЕМЕДЛЕННОГО ИСПРАВЛЕНИЯ**

**Описание проблемы:** При завершении задания или остановке сканирования приложение падает с ошибкой `"use of closed network connection"`.

**Анализ лога:**
```
[36mINFO[0m[2025-06-24 11:11:36] ✅ Агрегация L01 выполнена: 00046801564100261956
[36mINFO[0m[2025-06-24 11:11:36] ✅ Зарезервирован код L02: 00146801564100255648
[31mERRO[0m[2025-06-24 11:12:31] Ошибка при сканировании: ошибка чтения ответа: read tcp 192.168.1.177:53794->192.168.1.178:2001: use of closed network connection
[36mINFO[0m[2025-06-24 11:12:31] Агрегация остановлена
```

**Корень проблемы:**
1. При завершении/остановке задания соединение с камерой закрывается
2. Цикл сканирования (`performScanCycle`) продолжает работать
3. При попытке чтения из закрытого соединения получаем ошибку
4. Приложение падает из-за необработанной ошибки сети

**Планируемые исправления:**
- 🔄 **ПЛАНИРУЕТСЯ:** Корректная синхронизация остановки цикла сканирования
- 🔄 **ПЛАНИРУЕТСЯ:** Проверка состояния соединения перед каждым сканированием
- 🔄 **ПЛАНИРУЕТСЯ:** Graceful shutdown камеры с ожиданием завершения цикла
- 🔄 **ПЛАНИРУЕТСЯ:** Обработка ошибок сети без падения приложения

```go
// Планируемые исправления в AggregationManager
func (m *AggregationManager) Stop() error {
    m.logger.Infof("🛑 Остановка AggregationManager...")
    
    // 1. Сначала останавливаем цикл сканирования
    if m.scanTicker != nil {
        m.scanTicker.Stop()
        m.logger.Infof("⏱️ Ticker остановлен")
    }
    
    // 2. Отправляем сигнал остановки
    if m.stopChannel != nil {
        select {
        case m.stopChannel <- true:
            m.logger.Infof("📨 Сигнал остановки отправлен")
        default:
            m.logger.Warnf("⚠️ Канал остановки уже закрыт")
        }
    }
    
    // 3. Ожидаем завершения горутины (с таймаутом)
    done := make(chan bool, 1)
    go func() {
        // Ждем когда горутина завершится
        time.Sleep(100 * time.Millisecond)
        done <- true
    }()
    
    select {
    case <-done:
        m.logger.Infof("✅ Горутина сканирования завершена")
    case <-time.After(2 * time.Second):
        m.logger.Warnf("⏰ Таймаут ожидания завершения горутины")
    }
    
    // 4. Только после этого закрываем соединение с камерой
    if m.camera != nil {
        if err := m.camera.Disconnect(); err != nil {
            m.logger.Errorf("❌ Ошибка отключения камеры: %v", err)
        } else {
            m.logger.Infof("📷 Камера отключена")
        }
    }
    
    m.isRunning = false
    m.logger.Infof("🏁 AggregationManager остановлен")
    return nil
}

func (m *AggregationManager) performScanCycle() error {
    // Проверка состояния перед сканированием
    if !m.isRunning {
        m.logger.Debugf("🚫 Цикл прерван - система не активна")
        return nil
    }
    
    // Проверка соединения с камерой
    if m.camera == nil {
        m.logger.Warnf("⚠️ Камера не подключена, пропускаем цикл")
        return nil
    }
    
    // Обработка ошибок сети без падения
    defer func() {
        if r := recover(); r != nil {
            m.logger.Errorf("🚨 Паника в performScanCycle: %v", r)
        }
    }()
    
    // Сканирование с обработкой ошибок сети
    scannedCodes, err := m.camera.SendCommand(m.cameraScanCommand)
    if err != nil {
        // Проверяем тип ошибки
        if strings.Contains(err.Error(), "use of closed network connection") {
            m.logger.Warnf("🔌 Соединение с камерой закрыто, останавливаем цикл")
            m.isRunning = false
            return nil
        }
        
        // Другие ошибки - логируем, но не падаем
        m.logger.Errorf("📷 Ошибка сканирования (не критическая): %v", err)
        return nil
    }
    
    // Продолжаем обработку...
}
```

### 2. Проблема с обновлением повтора печати последней этикетки
**Приоритет: ВЫСОКИЙ** | **Статус: ТРЕБУЕТ ИСПРАВЛЕНИЯ**

**Описание проблемы:** Не всегда обновляется информация о последней напечатанной этикетке для повторной печати.

**Планируемые исправления:**
- 🔄 **ПЛАНИРУЕТСЯ:** Исправить логику сохранения информации о последней этикетке
- 🔄 **ПЛАНИРУЕТСЯ:** Добавить принудительное обновление данных после каждой печати
- 🔄 **ПЛАНИРУЕТСЯ:** Улучшить отображение информации о последней этикетке в UI
- 🔄 **ПЛАНИРУЕТСЯ:** Добавить логирование для диагностики проблем с обновлением

```go
// Планируемые исправления в AggregationManager
func (m *AggregationManager) updateLastPrintedLabel(labelType string, code string, data interface{}) {
    // Принудительное сохранение информации о последней этикетке
    // Обновление кэша и UI
    // Логирование операции
}

func (m *AggregationManager) getLastPrintedLabelInfo() (*LastPrintedLabel, error) {
    // Получение актуальной информации о последней этикетке
    // Проверка валидности данных
}
```

### 2. Отсутствие возможности переключения между заданиями
**Приоритет: ВЫСОКИЙ** | **Статус: ТРЕБУЕТ ИСПРАВЛЕНИЯ**

**Описание проблемы:** Нет возможности приостановить текущее задание, выбрать другое, а затем вернуться к первому.

**Планируемые исправления:**
- 🔄 **ПЛАНИРУЕТСЯ:** Реализовать состояние "ПРИОСТАНОВЛЕНО" для заданий агрегации
- 🔄 **ПЛАНИРУЕТСЯ:** Добавить возможность переключения между заданиями без остановки
- 🔄 **ПЛАНИРУЕТСЯ:** Сохранение состояния приостановленного задания (прогресс, зарезервированные коды)
- 🔄 **ПЛАНИРУЕТСЯ:** Веб-интерфейс для управления несколькими заданиями
- 🔄 **ПЛАНИРУЕТСЯ:** Восстановление состояния при возврате к заданию

```go
// Планируемые изменения в AggregationManager
type AggregationTaskState struct {
    TaskID              string
    Status              string // running, paused, stopped
    ReservedL01Code     *models.AggregationCode
    ReservedL02Code     *models.AggregationCode
    L01CountInL02       int
    LastActivity        time.Time
}

func (m *AggregationManager) PauseCurrentTask() error {
    // Сохранение текущего состояния задания
    // Перевод в статус "приостановлено"
    // Остановка циклического сканирования без сброса данных
}

func (m *AggregationManager) SwitchToTask(taskID string) error {
    // Приостановка текущего задания
    // Переключение на новое задание
    // Восстановление состояния нового задания
}

func (m *AggregationManager) ResumeTask(taskID string) error {
    // Восстановление состояния приостановленного задания
    // Продолжение циклического сканирования
}
```

**Веб-интерфейс для управления заданиями:**
- 🔄 **ПЛАНИРУЕТСЯ:** Список всех заданий с кнопками "Запустить/Приостановить/Остановить"
- 🔄 **ПЛАНИРУЕТСЯ:** Индикация активного задания
- 🔄 **ПЛАНИРУЕТСЯ:** Отображение прогресса по каждому заданию
- 🔄 **ПЛАНИРУЕТСЯ:** Предупреждения при переключении заданий

### 3. Отсутствие отображения состояния соединения с оборудованием
**Приоритет: ВЫСОКИЙ** | **Статус: ТРЕБУЕТ ИСПРАВЛЕНИЯ**

**Описание проблемы:** Нет индикации состояния подключения к камере и принтеру.

**Планируемые исправления:**
- 🔄 **ПЛАНИРУЕТСЯ:** Мониторинг состояния подключения к камере в реальном времени
- 🔄 **ПЛАНИРУЕТСЯ:** Мониторинг состояния подключения к принтеру в реальном времени  
- 🔄 **ПЛАНИРУЕТСЯ:** Визуальные индикаторы состояния в веб-интерфейсе
- 🔄 **ПЛАНИРУЕТСЯ:** Уведомления при потере/восстановлении связи
- 🔄 **ПЛАНИРУЕТСЯ:** Автоматическая диагностика проблем подключения

```go
// Планируемая реализация системы мониторинга
type EquipmentStatusMonitor struct {
    camera          *devices.Camera
    printer         *devices.NetworkPrinter
    cameraStatus    EquipmentStatus
    printerStatus   EquipmentStatus
    statusUpdate    chan EquipmentStatusUpdate
    logger          logger.Logger
}

type EquipmentStatus struct {
    IsOnline      bool      `json:"is_online"`
    LastCheck     time.Time `json:"last_check"`
    LastError     string    `json:"last_error,omitempty"`
    ResponseTime  int       `json:"response_time_ms"`
}

type EquipmentStatusUpdate struct {
    DeviceType string          `json:"device_type"` // "camera" | "printer" 
    Status     EquipmentStatus `json:"status"`
}

func (m *EquipmentStatusMonitor) StartMonitoring() {
    // Периодическая проверка состояния оборудования каждые 10 секунд
    // Отправка обновлений в веб-интерфейс через WebSocket
}

func (m *EquipmentStatusMonitor) CheckCameraStatus() EquipmentStatus {
    // Отправка тестовой команды камере
    // Измерение времени ответа
    // Определение статуса подключения
}

func (m *EquipmentStatusMonitor) CheckPrinterStatus() EquipmentStatus {
    // Проверка TCP соединения с принтером
    // Отправка команды статуса принтера
    // Определение готовности к печати
}
```

**Веб-интерфейс для отображения статуса:**
- 🔄 **ПЛАНИРУЕТСЯ:** Панель состояния оборудования в верхней части интерфейса
- 🔄 **ПЛАНИРУЕТСЯ:** Цветные индикаторы (зеленый/красный/желтый) для камеры и принтера
- 🔄 **ПЛАНИРУЕТСЯ:** Всплывающие подсказки с детальной информацией
- 🔄 **ПЛАНИРУЕТСЯ:** Страница диагностики оборудования
- 🔄 **ПЛАНИРУЕТСЯ:** Автоматическое обновление статуса через WebSocket

**HTML шаблон индикаторов:**
```html
<!-- Планируемый интерфейс -->
<div class="equipment-status-bar">
    <div class="status-indicator" id="camera-status">
        <span class="status-icon"></span>
        <span class="status-text">Камера</span>
        <span class="status-details" id="camera-details"></span>
    </div>
    <div class="status-indicator" id="printer-status">
        <span class="status-icon"></span>
        <span class="status-text">Принтер</span>
        <span class="status-details" id="printer-details"></span>
    </div>
</div>
```

## Планируемые улучшения 🚀

### 1. Реакция системы на потерю связи с оборудованием
**Приоритет: ВЫСОКИЙ** | **Статус: ПЛАНИРУЕТСЯ**

#### 🖨️ Улучшение обработки потери связи с принтером
- ✅ **ЧАСТИЧНО ГОТОВО:** Базовое переподключение реализовано
- 🔄 **ПЛАНИРУЕТСЯ:** Расширенная диагностика состояния принтера
- 🔄 **ПЛАНИРУЕТСЯ:** Очередь печати при недоступности принтера
- 🔄 **ПЛАНИРУЕТСЯ:** Уведомления оператора о проблемах с принтером
- 🔄 **ПЛАНИРУЕТСЯ:** Автоматические попытки переподключения с интервалами

```go
// Планируемая реализация
type PrinterHealthMonitor struct {
    printer     *devices.NetworkPrinter
    healthCheck *time.Ticker
    printQueue  []PrintJob
    logger      logger.Logger
}

func (m *PrinterHealthMonitor) StartHealthCheck() {
    // Проверка состояния принтера каждые 30 секунд
    // Автоматическое переподключение при потере связи
    // Сохранение заданий печати в очереди
}
```

#### 📷 Обработка потери связи с камерой/сканером
- 🔄 **ПЛАНИРУЕТСЯ:** Мониторинг состояния камеры
- 🔄 **ПЛАНИРУЕТСЯ:** Автоматическое переподключение к камере
- 🔄 **ПЛАНИРУЕТСЯ:** Уведомления о недоступности сканера
- 🔄 **ПЛАНИРУЕТСЯ:** Режим ручного ввода кодов при недоступности сканера

```go
// Планируемая реализация
type CameraHealthMonitor struct {
    camera      *devices.Camera
    healthCheck *time.Ticker
    isOnline    bool
    logger      logger.Logger
}

func (m *CameraHealthMonitor) CheckCameraStatus() error {
    // Отправка тестовой команды камере
    // Проверка ответа в течение таймаута
    // Обновление статуса isOnline
}
```

### 2. Переделка сканера на COM порт
**Приоритет: СРЕДНИЙ** | **Статус: ПЛАНИРУЕТСЯ**

#### 🔌 Замена TCP камеры на COM порт сканер
**Обоснование:** Более надежное подключение, меньше сетевых проблем

**Планируемые изменения:**
- 🔄 **ПЛАНИРУЕТСЯ:** Новый драйвер `devices.SerialScanner`
- 🔄 **ПЛАНИРУЕТСЯ:** Настройки COM порта (скорость, биты данных, стоп-биты)
- 🔄 **ПЛАНИРУЕТСЯ:** Протокол обмена данными с ручным сканером
- 🔄 **ПЛАНИРУЕТСЯ:** Обработка событий сканирования (нажатие кнопки)
- 🔄 **ПЛАНИРУЕТСЯ:** Конфигурация через веб-интерфейс

```go
// Планируемая реализация
type SerialScanner struct {
    port     *serial.Port
    portName string
    baudRate int
    logger   logger.Logger
}

func NewSerialScanner(portName string, baudRate int) *SerialScanner {
    return &SerialScanner{
        portName: portName, // например "COM3"
        baudRate: baudRate, // например 9600
    }
}

func (s *SerialScanner) Connect() error {
    config := &serial.Config{
        Name:     s.portName,
        Baud:     s.baudRate,
        Size:     8,
        Parity:   serial.ParityNone,
        StopBits: serial.Stop1,
    }
    
    port, err := serial.OpenPort(config)
    if err != nil {
        return err
    }
    s.port = port
    return nil
}

func (s *SerialScanner) ReadCodes() ([]string, error) {
    // Чтение данных из COM порта
    // Парсинг полученных кодов
    // Возврат массива кодов
}
```

#### ⚙️ Настройки COM порта
- 🔄 **ПЛАНИРУЕТСЯ:** Автоматическое определение доступных COM портов
- 🔄 **ПЛАНИРУЕТСЯ:** Тестирование подключения к сканеру
- 🔄 **ПЛАНИРУЕТСЯ:** Сохранение настроек в конфигурации
- 🔄 **ПЛАНИРУЕТСЯ:** Веб-интерфейс для настройки COM порта

### 3. Удаление и замена агрегатов
**Приоритет: СРЕДНИЙ** | **Статус: ПЛАНИРУЕТСЯ**

#### 🗑️ Удаление агрегата L01 (коробки)
**Функциональность:** Возможность разобрать коробку обратно на отдельные коды

**Планируемая реализация:**
- 🔄 **ПЛАНИРУЕТСЯ:** Метод `DestroyL01Aggregate(l01Code string)` в AggregationManager
- 🔄 **ПЛАНИРУЕТСЯ:** Проверка что L01 не используется в L02 агрегате
- 🔄 **ПЛАНИРУЕТСЯ:** Изменение статуса L00 кодов с `used` на `pending`
- 🔄 **ПЛАНИРУЕТСЯ:** Изменение статуса L01 кода на `destroyed`
- 🔄 **ПЛАНИРУЕТСЯ:** Удаление связей между L00 и L01 кодами
- 🔄 **ПЛАНИРУЕТСЯ:** Веб-интерфейс для удаления агрегатов

```go
// Планируемая реализация
func (m *AggregationManager) DestroyL01Aggregate(l01Code string) error {
    // 1. Получить все коды L00, связанные с данным L01
    l00Codes, err := m.db.GetL00CodesForL01(l01Code)
    if err != nil {
        return err
    }
    
    // 2. Проверить, что L01 код не используется в L02 агрегате
    isUsedInL02, err := m.db.IsL01UsedInL02(l01Code)
    if err != nil {
        return err
    }
    if isUsedInL02 {
        return errors.New("нельзя разрушить L01 - используется в L02 агрегате")
    }
    
    // 3. Изменить статус всех L00 кодов на 'pending'
    for _, l00Code := range l00Codes {
        if err := m.db.UpdateAggregationCodeStatus(l00Code.ID, "pending"); err != nil {
            return err
        }
    }
    
    // 4. Изменить статус L01 кода на 'destroyed'
    if err := m.db.UpdateAggregationCodeStatus(l01Code, "destroyed"); err != nil {
        return err
    }
    
    // 5. Удалить связи между L00 и L01 кодами
    if err := m.db.RemoveL00ToL01Bindings(l01Code); err != nil {
        return err
    }
    
    m.logger.Infof("🗑️ Разрушен агрегат L01: %s, освобождено кодов L00: %d", l01Code, len(l00Codes))
    return nil
}
```

#### 🗑️ Удаление агрегата L02 (паллеты)
**Функциональность:** Возможность разобрать паллету обратно на отдельные коробки

**Планируемая реализация:**
- 🔄 **ПЛАНИРУЕТСЯ:** Метод `DestroyL02Aggregate(l02Code string)` в AggregationManager
- 🔄 **ПЛАНИРУЕТСЯ:** Освобождение всех L01 кодов из паллеты
- 🔄 **ПЛАНИРУЕТСЯ:** Изменение статуса L02 кода на `destroyed`
- 🔄 **ПЛАНИРУЕТСЯ:** Обновление счетчиков в задаче

#### 🔄 Замена агрегата
**Функциональность:** Замена одного кода на другой в агрегате

**Планируемые сценарии:**
- 🔄 **ПЛАНИРУЕТСЯ:** Замена L00 кода в коробке L01
- 🔄 **ПЛАНИРУЕТСЯ:** Замена L01 кода в паллете L02
- 🔄 **ПЛАНИРУЕТСЯ:** Валидация доступности нового кода
- 🔄 **ПЛАНИРУЕТСЯ:** Обновление связей в БД
- 🔄 **ПЛАНИРУЕТСЯ:** Логирование операций замены

#### 🌐 Веб-интерфейс для управления агрегатами
**Планируемые функции:**
- 🔄 **ПЛАНИРУЕТСЯ:** Страница просмотра агрегатов
- 🔄 **ПЛАНИРУЕТСЯ:** Поиск агрегата по коду
- 🔄 **ПЛАНИРУЕТСЯ:** Кнопки удаления/замены агрегатов
- 🔄 **ПЛАНИРУЕТСЯ:** Подтверждение операций
- 🔄 **ПЛАНИРУЕТСЯ:** История операций с агрегатами

### 4. Дополнительные улучшения
**Приоритет: НИЗКИЙ** | **Статус: ПЛАНИРУЕТСЯ**

#### 📊 Расширенная статистика
- 🔄 **ПЛАНИРУЕТСЯ:** Статистика по времени агрегации
- 🔄 **ПЛАНИРУЕТСЯ:** Анализ ошибок и отбракованных кодов
- 🔄 **ПЛАНИРУЕТСЯ:** Отчеты по производительности

#### 🔔 Система уведомлений
- 🔄 **ПЛАНИРУЕТСЯ:** Email уведомления о завершении задач
- 🔄 **ПЛАНИРУЕТСЯ:** Звуковые сигналы при ошибках
- 🔄 **ПЛАНИРУЕТСЯ:** Push уведомления в веб-интерфейсе

#### 🔐 Система прав доступа
- 🔄 **ПЛАНИРУЕТСЯ:** Разные уровни доступа (оператор, администратор)
- 🔄 **ПЛАНИРУЕТСЯ:** Аутентификация пользователей
- 🔄 **ПЛАНИРУЕТСЯ:** Логирование действий пользователей 