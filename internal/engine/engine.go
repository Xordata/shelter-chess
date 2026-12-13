// Package engine — контракт шахматного движка Shelter Chess.
//
// Реальный поиск (PUCT-MCTS + int8-сеть) появится позже; сейчас каркас
// держит живым UCI-контракт и точки расширения (уровни, бюджеты).
package engine

import "errors"

// Options — параметры поиска на один ход.
type Options struct {
	// Simulations — бюджет симуляций MCTS. 0 = дефолт от Level.
	Simulations int
	// Level — уровень сложности 1..5 (влияет на бюджет и температуру root'а).
	Level int
	// TimeMs — бюджет времени на ход, мс. 0 = без ограничения.
	TimeMs int
	// Repeats — счётчик позиций партии (ключи board.PositionKey).
	// Ходы, воссоздающие уже виденную позицию, штрафуются поиском.
	Repeats map[string]int
	// Tactics — корневой фильтр зевков (не вешать фигуры, брать бесплатные).
	Tactics bool
	// Threads — воркеров root-параллельного MCTS. 0/1 = последовательный поиск.
	Threads int
	// Reuse — наследовать прогретое дерево прошлого хода (root tree reuse).
	Reuse bool
	// NoSolver — выключить решатель мата в корне (A/B-эксперименты).
	NoSolver bool
	// NoBoost — выключить адаптивный бюджет (×2 sims под матовой угрозой).
	NoBoost bool
	// Locked — ключи UCI-опций, заданные командной строкой: setoption их не меняет.
	Locked map[string]bool
	// Net — путь загруженной сети ("" = Material-заглушка). Только для info string.
	Net string
	// Name — строка "id name" в UCI-рукопожатии (GUI покажет её в PGN).
	// Пусто = "Shelter Chess 0.1.0".
	Name string
	// Cfg — тег источника настроек для info string (например "ini:shelterchess-bot.ini").
	Cfg string
}

// Engine — контракт: принять позицию (FEN) и вернуть ход в UCI-нотации (e2e4).
type Engine interface {
	Move(fen string, opts Options) (string, error)
}

// Stat — сводка поиска для стандартных UCI-строк info (график оценки в GUI).
type Stat struct {
	Value float64 // оценка корня со стороны хода (шкала сети: [-1..1])
	Nodes int     // симуляций в корне
	MateN int     // выбранный ход — мат за N наших ходов (0 = не мат)
}

// StatReporter — необязательный контракт: ход + статистика (реализует mcts.Engine).
type StatReporter interface {
	MoveWithStat(fen string, opts Options) (string, Stat, error)
}

// ErrNotImplemented — движок-заглушка ещё не умеет ходить.
var ErrNotImplemented = errors.New("shelter-chess: move generator not implemented yet")

// Stub — заглушка Engine без генератора ходов (каркас до появления MCTS).
type Stub struct{}

// Move всегда возвращает ErrNotImplemented.
func (Stub) Move(string, Options) (string, error) { return "", ErrNotImplemented }
