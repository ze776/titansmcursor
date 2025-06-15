# План реализации режима Агрегации

## Обновление от 15.06.2025 ✅

**ТЕКУЩИЙ СТАТУС:** Полная инфраструктура агрегации с переносом в БД реализована!

С учетом полной спецификации файлов `IN_AGGREGATION` (см. [docs-aggregation-files.md](docs-aggregation-files.md)) и **завершенной реализации** всех базовых компонентов включая перенос файлов в БД план обновлен.

**Реализовано:**
- ✅ Парсер файлов IN_AGGREGATION 
- ✅ Валидатор файлов агрегации с полными проверками
- ✅ Модели данных (AggregationFile, AggregationTask, AggregationCode)
- ✅ **БД методы для агрегации (SaveAggregationTask, SaveAggregationCodes, GetAggregationTaskByID и др.)**
- ✅ **Метод ProcessAggregationFileToDatabase - полный цикл переноса файла в БД**
- ✅ Генерация результатов в формате OUT_AGGREGATION_LVL1/LVL2 с CDATA
- ✅ Интеграция в FileManager с принципами KISS/DRY
- ✅ **Комплексное тестирование переноса файлов в БД (протестировано на 2 файлах)**
- ✅ **Система печати этикеток агрегации L01/L02 (16.06.2025)**
- ✅ **TSPL шаблоны для коробок и паллет с экранированием кавычек**
- ✅ **GS1 форматирование штрих-кодов и тестирование печати**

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

### Этап 2: Логика циклического сканирования 🔄 СЛЕДУЮЩИЙ (2-3 дня)
- 🔄 **ТЕКУЩИЙ:** Сервис агрегации с циклическим сканированием
- 🔄 **ПЛАНИРУЕТСЯ:** Интеграция со сканером (команды каждые 2 сек)
- 🔄 **ПЛАНИРУЕТСЯ:** Обработка результатов сканирования
- 🔄 **ПЛАНИРУЕТСЯ:** Валидация и агрегация кодов L01
- 🔄 **ПЛАНИРУЕТСЯ:** Агрегация кодов L02 (для full mode)

### Этап 3: TCP принтер TSPL (1 день)
- [ ] Реализация TCP клиента для принтера
- [ ] Генерация TSPL команд для этикеток
- [ ] Генерация TSPL команд для дубликатов (с меткой "ДУБЛИКАТ")
- [ ] Интеграция с процессом агрегации
- [ ] Тестирование печати

### Этап 4: Дополнительные операции (1 день)
- [ ] Реализация разрушения агрегата L01
- [ ] Реализация повторной печати этикеток
- [ ] Валидация операций (нельзя разрушить L01 если используется в L02)
- [ ] Логирование операций разрушения

### Этап 5: Интеграция и UI (1-2 дня)
- [ ] Мониторинг файлов
- [ ] Веб-интерфейс с управлением агрегацией
- [ ] Кнопки разрушения агрегата и повторной печати в UI
- [ ] Генерация результатов
- [ ] Логирование процесса

### Этап 6: Тестирование (1 день)
- [ ] Утилита `cmd/test-aggregation`
- [ ] Интеграционные тесты
- [ ] Тестирование с реальными файлами
- [ ] Тестирование циклического сканирования
- [ ] Тестирование разрушения агрегатов
- [ ] Тестирование повторной печати

## Файлы для создания

```
✅ СОЗДАНЫ:
internal/
├── models/
│   ├── aggregation_file.go      # ✅ Модель файла агрегации
│   ├── aggregation_task.go      # ✅ Модели БД задач
│   └── aggregation_code.go      # ✅ Модели БД кодов  
├── db/
│   └── sqlite.go                # ✅ Расширен методами агрегации
├── service/
│   ├── aggregation_validator.go # ✅ Валидация
│   └── files.go                 # ✅ Расширен для агрегации + ProcessAggregationFileToDatabase

cmd/
├── test-aggregation-validator/
│   └── main.go                  # ✅ Демо валидатора
├── test-aggregation-parser/
│   └── main.go                  # ✅ Демо парсера + тест переноса в БД
└── test-aggregation-db/
    └── main.go                  # ✅ Тест методов БД

docs/
└── test_valid_aggregation.xml   # ✅ Тестовый файл

🔄 В РАЗРАБОТКЕ:
internal/
├── service/
│   ├── aggregation_service.go   # Основной сервис с циклическим сканированием
│   ├── aggregation_result.go    # Генерация результатов (частично в files.go)
│   └── tspl_printer.go          # TCP принтер TSPL
└── web/
    └── aggregation_handler.go   # HTTP обработчики

migrations/
└── 004_add_aggregation_tables.sql

templates/
└── aggregation.html             # Веб-интерфейс
```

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

## Контакты

**Залоско Евгений Сергеевич**
- Email: ze7694@gmail.com
- Телефон: +79991392090
- Telegram/WhatsApp 