# Проект «Смешивание жира и лецитина"
Delta AS300  
Автор: Залоско Евгений Сергеевич  
e-mail: ze7694@gmail.com Telegram / WhatsApp +7 999 139-20-90  

---

## 1. Назначение
Автоматическое приготовление партии массы `SP_Total` ± `Tol_Total` кг  
в пропорции **жир : лецитин = 2 : 1** с контролем времени, возможностью паузы и обработкой аварий.

## 2. Переменные (редактируются с HMI)

| Имя | Тип | Назначение | Дефолт |
|-----|-----|------------|--------|
| `SP_Total`        | REAL | Целевая масса партии, кг                 | `1000.0` |
| `Tol_Total`       | REAL | Допуск полной массы, кг                  | `10.0`   |
| `Ratio_Fat`       | REAL | Доля жира                                | `0.666667` |
| `Ratio_Lec`       | REAL | Доля лецитина                            | `0.333333` |
| `Delay_Lec_Drain` | TIME | Выдержка стекания лецитина               | `T#60s` |
| `Mix_Time`        | TIME | Время перемешивания                      | `T#5m`  |
| `PreStop_Lec`     | REAL | Упреждение остановки насоса лец., кг     | `2.0`   |
| `PreSlow_Fat`     | REAL | Порог переключения жира на «Slow», кг    | `10.0`  |
| `PreStop_Fat`     | REAL | Упреждение остановки насоса жира, кг     | `3.0`   |
| `MaxTime_Lec`     | TIME | Тайм-аут дозирования лецитина            | `T#5m`  |
| `MaxTime_Fat`     | TIME | Тайм-аут дозирования жира (Fast+Slow)    | `T#10m` |

## 3. Входы / Выходы ПЛК

| Вход | Тип | Назначение |
|------|-----|------------|
| `Weight`      | REAL | Текущий вес на платформенных весах, кг |
| `Start_Cycle` | BOOL | Пуск новой партии |
| `Pause`       | BOOL | Пауза / Продолжить |
| `FaultReset`  | BOOL | Сброс аварии (кнопка) |
| `FaultInputs` | BOOL | Сводный аварийный сигнал (грибок, давление…) |

| Выход | Тип | Оборудование |
|-------|-----|--------------|
| `Pump_Lec`    | BOOL | Насос лецитина |
| `Pump_Fat_HI` | BOOL | Насос жира — высокая скорость |
| `Pump_Fat_LO` | BOOL | Насос жира — низкая скорость |
| `Mixer`       | BOOL | Мешалка |

### 3.1 Примечание по сбросу аварии
`FaultReset` подаётся только с отдельной кнопки «Сброс аварии»/элемента HMI, чтобы исключить самопроизвольный автозапуск.

### 3.2 Проверка режима насосов (Auto)
Перед запуском цикла MixBatch убеждается, что все связанные насосы находятся в режиме `Auto`. Иначе выдаётся сообщение «Переключите насос X в Auto».

## 4. Машина состояний процесса смешивания

```plantuml
@startuml
[*] --> Idle
Idle --> AddLec       : Start_Cycle
AddLec --> WaitLec    : Weight >= W0 + LecNeed - PreStop_Lec
AddLec --> Fault      : StepTimer_Lec timeout
WaitLec --> AddFatFast: Delay_Lec_Drain done
AddFatFast --> AddFatSlow : Weight >= SP_Total - PreSlow_Fat
AddFatFast --> Fault      : StepTimer_Fat timeout
AddFatSlow --> Mixing     : Weight >= SP_Total - PreStop_Fat
AddFatSlow --> Fault      : StepTimer_Fat timeout
Mixing --> Done           : MixTimer done
Done --> Idle             : Start_Cycle

state AddLec, WaitLec, AddFatFast, AddFatSlow, Mixing {
  --> Paused : Pause
  --> Fault  : FaultInputs
}
Paused --> (return) : Pause off
Fault  --> (return) : FaultReset & FaultInputs=0
@enduml
```

## 5. Таймеры контроля шага
* `StepTimer_Lec` (`MaxTime_Lec`) — старт при входе в **AddLec**.  
* `StepTimer_Fat` (`MaxTime_Fat`) — старт при входе в **AddFatFast**, не сбрасывается во **AddFatSlow**.  
* Срабатывание любого тайм-аута → переход в **Fault**.

## 6. Подробный алгоритм шагов
1. **Idle** – ожидание `Start_Cycle`.  
2. **AddLec** – расчёт `LecNeed`, включение насоса лецитина, остановка за `PreStop_Lec`.  
3. **WaitLec** – выдержка `Delay_Lec_Drain`, фиксация веса `W1`.  
4. **AddFatFast** – быстрый режим насоса жира, переключение на Slow за `PreSlow_Fat`.  
5. **AddFatSlow** – финишная подача, остановка за `PreStop_Fat`.  
6. **Mixing** – мешалка ON на `Mix_Time`.  
7. **Done** – партия готова, ожидание нового пуска.  
8. **Paused / Fault** – возможна пауза или авария с возвратом через `PrevState`.

## 7. Skeleton Structured Text (MixBatch)
```iecst
(* упрощённый фрагмент — полный код см. в репо *)
FUNCTION_BLOCK FB_MixBatch
VAR_INPUT
    Weight, Start_Cycle, Pause, FaultReset, FaultInputs : BOOL;
END_VAR
VAR_OUTPUT
    Pump_Lec, Pump_Fat_HI, Pump_Fat_LO, Mixer : BOOL;
    MixReady : BOOL;   (* сигнал для FB_Doser *)
END_VAR
(* параметры передаются через VAR_IN_OUT — см. таблицу *)
// ... код автомата, описанный в документе ...
```

## 8. Подключение оборудования
* Насосы — релейные модули или частотники (2 входа HI/LO).  
* Весы — Modbus-RTU или аналоговый модуль (частота опроса ≤ 0,2 с).  
* Кнопки Пуск/Пауза/Сброс — панель HMI или механические кнопки.

## 9. Возможные улучшения
* Адаптивное `PreStop_*` (учёт фактической инерции).  
* Датчик потока для быстрого обнаружения разрыва шланга.  
* Автокалибровка весов и логирование партий.

## 10. Переход к дозированию готовой смеси
После завершения шага **Mixing** и перехода в **Done** контроллер выставляет `MixReady = TRUE`. Этот сигнал подключается ко входу `FB_Doser`.

---
© 2025 Залоско Е. С.