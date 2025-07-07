SIZE 100mm,70mm
GAP 3 mm,0
CODEPAGE UTF-8
SET PEEL ON
DIRECTION 1
CLS

REM Переменные шаблона:
REM A$ = название продукта
REM B$ = дата производства  
REM C$ = данные штрих-кода
REM D$ = количество в коробе

BLOCK 100,50,1000,200,"ROMAN.TTF",0,0,14,A$
TEXT 100,250,"ROMAN.TTF",0,0,15,"Дата производства: " + B$
TEXT 100,350,"ROMAN.TTF",0,0,15,"Количество в коробе: " + D$

DMATRIX 500,400,300,300,c126,x10,18,18,C$
PRINT 1 