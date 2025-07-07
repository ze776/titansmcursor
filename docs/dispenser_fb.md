# FB_Doser — блок дозирования готовой смеси
Delta AS300  
Автор: Залоско Евгений Сергеевич  
e-mail: ze7694@gmail.com | Telegram / WhatsApp +7 999 139-20-90

---

## 1. Назначение
Дозирование готовой смеси поршневым/объёмным насосом.  
1 импульс геркона = 1 оборот = `WeightPerPulse` кг смеси.

## 2. Параметры (HMI)
| Имя | Тип | Описание | Дефолт |
|-----|-----|----------|--------|
| `WeightPerPulse` | REAL | Масса смеси на импульс, кг | `0.150` |
| `DoseWeight`     | REAL | Требуемая масса дозы, кг   | `5.0` |
| `TolDose`        | REAL | Допуск, кг                 | `0.02` |
| `PreStopDose`    | REAL | Упреждение остановки, кг   | `0.10` |
| `MaxDoseTime`    | TIME | Тайм-аут дозирования       | `T#20s` |

## 3. Интерфейс
### Входы
| Имя | Тип | Назначение |
|-----|-----|------------|
| `Pulse` | BOOL | Импульс геркона (фронт) |
| `MixReady` | BOOL | Смесь готова (из MixBatch) |
| `StartDose` | BOOL | Команда «Дозировать» |
| `Pause` | BOOL | Пауза |
| `FaultInputs` | BOOL | Аварии системы |
| `FaultReset` | BOOL | Сброс Fault |

### Выходы
| Имя | Тип | Назначение |
|-----|-----|------------|
| `PumpCmd` | BOOL | Пуск насоса (идёт в FB_Pump) |
| `DoseDone` | BOOL | Доза готова |
| `Fault` | BOOL | Ошибка дозирования |

## 4. Диаграмма состояний
```plantuml
@startuml
[*] --> Idle
Idle --> WaitReady : StartDose
WaitReady --> Dosing : MixReady
WaitReady --> Fault  : !MixReady & Timeout
Dosing --> Done   : DoseAcc >= DoseWeight - TolDose
Dosing --> Fault  : StepTimer timeout
state Idle, WaitReady, Dosing {
  --> Paused : Pause
  --> Fault  : FaultInputs
}
Paused --> (return) : Pause off
Fault --> Idle : FaultReset & MixReady
@enduml
```

## 5. Skeleton ST (сокращённо)
```iecst
FUNCTION_BLOCK FB_Doser
VAR_INPUT Pulse, MixReady, StartDose, Pause, FaultInputs, FaultReset : BOOL;
VAR_OUTPUT PumpCmd, DoseDone, Fault : BOOL;
VAR_IN_OUT WeightPerPulse, DoseWeight, TolDose, PreStopDose : REAL;
VAR_IN_OUT MaxDoseTime : TIME;
VAR
    State : (Idle, WaitReady, Dosing, Done, Paused, Fault) := Idle;
    PulseCnt : DINT; DoseAcc : REAL; Timer : TON; PrevPulse : BOOL;
END_VAR

IF Pulse AND NOT PrevPulse THEN PulseCnt:=PulseCnt+1; END_IF;
PrevPulse:=Pulse;
DoseAcc := REAL(PulseCnt)*WeightPerPulse;

CASE State OF
    Idle:
        DoseDone:=FALSE; PumpCmd:=FALSE; PulseCnt:=0;
        IF StartDose THEN
            IF MixReady THEN Timer(IN:=TRUE,PT:=MaxDoseTime); State:=Dosing; PumpCmd:=TRUE;
            ELSE Fault:=TRUE; State:=Fault; END_IF
        END_IF
    Dosing:
        IF DoseAcc >= DoseWeight - PreStopDose THEN PumpCmd:=FALSE; END_IF
        IF DoseAcc >= DoseWeight - TolDose THEN Timer(IN:=FALSE); DoseDone:=TRUE; State:=Done; END_IF
        IF Timer.Q THEN Fault:=TRUE; State:=Fault; PumpCmd:=FALSE; END_IF
    Done:
        IF NOT StartDose THEN State:=Idle; END_IF
    Paused:
        PumpCmd:=FALSE; IF NOT Pause THEN State:=Idle; END_IF
    Fault:
        PumpCmd:=FALSE; IF FaultReset AND MixReady THEN Fault:=FALSE; State:=Idle; END_IF
END_CASE

IF Pause AND (State=Dosing) THEN State:=Paused; END_IF;
IF FaultInputs THEN Fault:=TRUE; State:=Fault; PumpCmd:=FALSE; END_IF;
```

## 6. Интеграция
`PumpCmd` → `FB_Pump.CmdStart` дозировочного насоса.  
`MixReady` берём из флага **MixBatch**.  
После `DoseDone` HMI разрешает следующую дозу.

---
© 2025 Залоско Е. С.
