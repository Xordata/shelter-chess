# Shelter Chess

Нейронный шахматный движок в духе AlphaZero: чистый Go, `CGO_ENABLED=0`,
протокол UCI, int8-сеть встроена в бинарник (`go:embed`).

Самостоятельный проект: любой UCI-клиент — GUI, тест-фреймворк или
UI-модуль большей системы — просто запускает бинарь pipe'ом.

## Конвейер (планируемая инфраструктура)

| Звено | Машина | Что делает |
|---|---|---|
| Учитель (6–8×96) | тренировочная (Strix Halo, 65 Вт) | самоигра, реанализ, SPRT; данные на внешнем HDD |
| Ученик (4×64 int8, QAT) | тренировочная | дистилляция под деплой-бюджет |
| Воркер самоигры | рабочий ноутбук | RAM-disk буфер → пакетная синхронизация на HDD |
| Движок (этот репозиторий) | целевое устройство (Orange Pi 4 Pro) и всё, где UCI | PUCT-MCTS + int8-интерпретатор |

Все артефакты обучения — на внешнем CMR-HDD (`/data`), запись
пачками последовательными сегментами (щадим NVMe рабочих машин).
Финальные веса (~2 МБ) — дублировать в git.

## Состояние

- Живой UCI-контракт (`uci`/`isready`/`setoption`/`position`/`go`/`quit`).
- `internal/board`: позиция, FEN, легальный генератор ходов (0x88),
  make/unmake — проверен perft (startpos до 5, Kiwipete до 4, pos3/4/6).
- `engine.Random` — случайный легальный ход (запасной вариант для тестов).
- `internal/mcts`: PUCT-поиск (temp-выбор root, терминалы мат/пат),
  эвристика-заглушка `Material` (policy с приоритетом взятий/шахов),
  адаптер `mcts.Engine` под контракт `engine.Engine`; UCI ходит через MCTS.
- `internal/netint8`: формат SCH1 (Serialize/Parse) + прямой проход
  (conv3×3, FC, GAP, skip — fake-quant int8), верификация независимым
  Python-референсом (`training/ref_forward.py`); `mcts.NetEvaluator`
  подключает сеть как оценщик PUCT (плоскости v0: 17).
- `internal/segments`: формат SSG1 (партии самоигры, CRC32) + воркер
  `cmd/selfplay` (MCTS vs MCTS → сегмент) + Python-ридер `training/read_segment.py`.
- `training/`: PyTorch-модель графа SCH1 (импорт/экспорт), датасет SSG1,
  трейн-луп, контрактный `test_parity.py` (треугольник Go↔ref↔PyTorch).
  Конвейер замкнут: selfplay → обучение → SCH1 → Go-интерпретатор.
- `cmd/match` — матчи сторон с перфо-Эло (задел под SPRT); UCI-бинарь принимает `-net`.
- Дальше по плану: бутстрап-датасет (дистилляция Stockfish) → учитель → самоигра.

## Сборка

```
go build -trimpath ./cmd/shelterchess
# кросс-сборка под OPI:
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o shelterchess-arm64 ./cmd/shelterchess
```

Проверка цикла: `echo -e 'uci\nisready\nquit' | ./shelterchess`.

## Документация

- `docs/architecture.md` — модули, формат сети, формат сегментов, уровни сложности.
- `scripts/hdd-layout.sh` — разметка внешнего HDD тренировочной машины.
