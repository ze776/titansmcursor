 # FB_Pump — универсальный блок управления насосом
Delta AS300  
Автор: Залоско Евгений Сергеевич  
e-mail: ze7694@gmail.com | Telegram / WhatsApp +7 999 139-20-90

---

## 1. Назначение
Инкапсуляция «электромеханики» насоса/двигателя: проверки автомата, подтверждение пускателя, тайм-ауты, ручной/авто-режим.

## 2. Интерфейс
| Порт | Тип | Описание |
|------|-----|----------|
| **CmdStart** | BOOL IN | Команда «Пуск» от технологии (MixBatch / Doser) |
| **CmdStop**  | BOOL IN | Команда «Стоп» |
| **BreakerNC** | BOOL IN | NC-контакт входного автомата (TRUE = замкнут) |
| **ContactorAux** | BOOL IN | NO-допконтакт пускателя |
| **Mode** | (Auto, Manual) IN | Выбор режима |
| **ManualRunCmd** | BOOL IN | Кнопка «Пуск (ручн.)» при Mode=Manual |
| **RunTimeout** | TIME IN | Макс. время срабатывания пускателя |
| **StopTimeout** | TIME IN | Макс. время размыкания |
| **CoilON** | BOOL OUT | Управление катушкой пускателя |
| **Ready**  | BOOL OUT | Насос готов (Breaker OK, нет Fault) |
| **Running**| BOOL OUT | Пускатель подтверждён |
| **Fault**  | BOOL OUT | Ошибка (Breaker OFF, тайм-аут и т.д.) |

## 3. Диаграмма состояний (Auto)
```plantuml
@startuml
[*] --> Idle
Idle --> PreStart : CmdStart & BreakerNC
PreStart --> Run     : ContactorAux ON
PreStart --> Fault   : StartTON timeout
Run --> StopReq      : CmdStop
StopReq --> Idle     : ContactorAux OFF
StopReq --> Fault    : StopTON timeout
AnyState --> Fault   : !BreakerNC
Fault --> Idle       : CmdStop & BreakerNC
@enduml
```

## 3.1 Логика Manual
* `CoilON := ManualRunCmd AND BreakerNC`  
* Подтверждение пускателя и тайм-ауты действуют как обычно.  
* Технолог видит `Running`, `Fault`, но автоматика не вмешивается.

## 4. Skeleton ST
```iecst
FUNCTION_BLOCK FB_Pump
VAR_INPUT
    CmdStart, CmdStop, BreakerNC, ContactorAux, ManualRunCmd : BOOL;
    Mode : (Auto, Manual);
    RunTimeout : TIME := T#3s;
    StopTimeout : TIME := T#2s;
END_VAR
VAR_OUTPUT
    CoilON, Ready, Running, Fault : BOOL;
END_VAR
VAR
    State : (Idle, PreStart, Run, StopReq, Fault) := Idle;
    TON_Start, TON_Stop : TON;
END_VAR

CASE Mode OF
    Manual:
        CoilON := ManualRunCmd AND BreakerNC;
        Running := CoilON AND ContactorAux;
        (* Fault генерируем если Breaker открыт либо CoilON=TRUE без подтверждения > RunTimeout *)
        IF CoilON AND NOT ContactorAux THEN
            TON_Start(IN:=TRUE, PT:=RunTimeout);
            IF TON_Start.Q THEN Fault := TRUE; END_IF
        ELSE
            TON_Start(IN:=FALSE);
        END_IF
        IF NOT BreakerNC THEN Fault := TRUE; END_IF
        Ready := FALSE;

    Auto:
        (* классический автомат, см. диаграмму *)
        CASE State OF
            Idle:
                CoilON := FALSE; Running := FALSE; Ready := BreakerNC AND NOT Fault;
                IF CmdStart AND BreakerNC THEN
                    CoilON := TRUE;
                    TON_Start(IN:=TRUE, PT:=RunTimeout);
                    State := PreStart;
                END_IF
            PreStart:
                IF ContactorAux THEN
                    TON_Start(IN:=FALSE); Running := TRUE; State := Run;
                ELSIF TON_Start.Q OR NOT BreakerNC THEN
                    Fault := TRUE; CoilON:=FALSE; TON_Start(IN:=FALSE); State := Fault;
                END_IF
            Run:
                IF CmdStop OR NOT BreakerNC THEN
                    CoilON := FALSE; TON_Stop(IN:=TRUE, PT:=StopTimeout); State := StopReq;
                END_IF
            StopReq:
                IF NOT ContactorAux THEN
                    TON_Stop(IN:=FALSE); State := Idle;
                ELSIF TON_Stop.Q OR NOT BreakerNC THEN
                    Fault := TRUE; TON_Stop(IN:=FALSE); State := Fault;
                END_IF
            Fault:
                CoilON := FALSE; Running := FALSE; Ready := FALSE;
                IF CmdStop AND BreakerNC THEN Fault := FALSE; State := Idle; END_IF
        END_CASE;
END_CASE;
```

---
© 2025 Залоско Е. С.
