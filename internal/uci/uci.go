// Package uci — цикл протокола UCI (stdin/stdout).
// Реализован минимальный, но честный набор команд, чтобы любого
// UCI-клиента можно было подключать с первого дня.
package uci

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Xordata/shelter-chess/internal/board"
	"github.com/Xordata/shelter-chess/internal/engine"
)

// orDefault — s, если непустая, иначе def.
func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

// Run читает UCI-команды из in и пишет ответы в out до quit или EOF.
// defaults (необязательный) — стартовые опции вместо Level 3 / Tactics on.
func Run(in io.Reader, out io.Writer, eng engine.Engine, defaults ...engine.Options) error {
	sc := bufio.NewScanner(in)
	bw := bufio.NewWriter(out)
	w := func(s string) {
		fmt.Fprintln(bw, s)
		bw.Flush()
	}
	cur, _ := board.ParseFEN(board.StartFEN)
	opts := engine.Options{Level: 3, TimeMs: 500, Tactics: true, Reuse: true}
	if len(defaults) > 0 {
		opts = defaults[0]
	}
	hist := map[string]int{}
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) == 0 {
			continue
		}
		switch fields[0] {
		case "uci":
			name := "Shelter Chess 0.1.0"
			if opts.Name != "" {
				name = opts.Name
			}
			w("id name " + name)
			w("id author Xordata")
			w(fmt.Sprintf("option name Level type spin default %d min 1 max 5", opts.Level))
			w(fmt.Sprintf("option name Simulations type spin default %d min 0 max 10000", opts.Simulations))
			w(fmt.Sprintf("option name MoveTimeMs type spin default %d min 10 max 60000", opts.TimeMs))
			w(fmt.Sprintf("option name Tactics type check default %v", opts.Tactics))
			w("option name Threads type spin default 1 min 1 max 64")
			w(fmt.Sprintf("option name Reuse type check default %v", opts.Reuse))
			w("option name Solver type check default true")
			w("option name Boost type check default true")
			w("uciok")
		case "isready":
			w("readyok")
		case "setoption":
			applyOption(&opts, fields)
		case "ucinewgame":
			cur, _ = board.ParseFEN(board.StartFEN)
			hist = map[string]int{}
		case "position":
			fen, moves := parsePosition(fields)
			nb, err := board.ApplyUCIMoves(fen, moves)
			if err != nil {
				w("info string " + err.Error())
			} else {
				cur = nb
				hist = buildHistory(fen, moves)
			}
		case "go":
			o := opts
			o.Repeats = hist
			netName := o.Net
			if netName == "" {
				netName = "material"
			}
			keys := make([]string, 0, len(o.Locked))
			for k := range o.Locked {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			w(fmt.Sprintf("info string %s net=%s level=%d sims=%d movetime=%d tactics=%v reuse=%v cli=[%s] go=[%s]",
				orDefault(o.Cfg, "cli"), filepath.Base(netName), o.Level, o.Simulations, o.TimeMs, o.Tactics, o.Reuse,
				strings.Join(keys, ","), strings.Join(fields[1:], " ")))
			start := time.Now()
			var st engine.Stat
			var mv string
			var err error
			if sr, ok := eng.(engine.StatReporter); ok {
				mv, st, err = sr.MoveWithStat(cur.FEN(), o)
			} else {
				mv, err = eng.Move(cur.FEN(), o)
			}
			if err != nil {
				w("info string " + err.Error())
				mv = "(none)"
			} else {
				// стандартная строка для GUI (график оценки, узлы, PV):
				// value сети — шкала tanh(cp/300), обратное преобразование в cp.
				ms := time.Since(start).Milliseconds()
				if ms < 1 {
					ms = 1
				}
				v := st.Value
				if v > 0.999 {
					v = 0.999
				}
				if v < -0.999 {
					v = -0.999
				}
				score := fmt.Sprintf("cp %d", int(math.Atanh(v)*300))
				if st.MateN > 0 {
					score = fmt.Sprintf("mate %d", st.MateN)
				}
				w(fmt.Sprintf("info depth 1 score %s nodes %d nps %d time %d pv %s",
					score, st.Nodes, int64(st.Nodes)*1000/ms, ms, mv))
			}
			w("bestmove " + mv)
		case "quit":
			return nil
		}
	}
	return sc.Err()
}

// parsePosition разбирает `position [fen <fen> | startpos] [moves ...]`.
func parsePosition(fields []string) (string, []string) {
	fen := board.StartFEN
	rest := fields[1:]
	if len(rest) > 0 && rest[0] == "fen" {
		rest = rest[1:]
		parts := make([]string, 0, 6)
		for _, f := range rest {
			if f == "moves" {
				break
			}
			parts = append(parts, f)
		}
		if len(parts) >= 4 {
			fen = strings.Join(parts, " ")
		}
		rest = rest[len(parts):]
	} else if len(rest) > 0 && rest[0] == "startpos" {
		rest = rest[1:]
	}
	var moves []string
	if len(rest) > 0 && rest[0] == "moves" {
		moves = rest[1:]
	}
	return fen, moves
}

// buildHistory — счётчик позиций партии (стартовая + после каждого хода)
// для анти-повторного штрафа в поиске.
func buildHistory(fen string, moves []string) map[string]int {
	h := map[string]int{}
	b, err := board.ParseFEN(fen)
	if err != nil {
		return h
	}
	h[board.PositionKey(b.FEN())]++
	for _, m := range moves {
		mv, err := b.ParseMove(m)
		if err != nil {
			break
		}
		b.Make(mv)
		h[board.PositionKey(b.FEN())]++
	}
	return h
}

// applyOption поддерживает `setoption name <Key> value <v>` для наших опций.
func applyOption(opts *engine.Options, fields []string) {
	if len(fields) < 4 || fields[1] != "name" {
		return
	}
	key := strings.ToLower(fields[2])
	valIdx := -1
	for i, f := range fields {
		if strings.EqualFold(f, "value") && i+1 < len(fields) {
			valIdx = i + 1
			break
		}
	}
	if valIdx < 0 {
		return
	}
	raw := fields[valIdx]
	if opts.Locked[key] {
		return
	}
	if key == "tactics" || key == "reuse" || key == "solver" || key == "boost" {
		v := raw == "1" || strings.EqualFold(raw, "true")
		switch key {
		case "tactics":
			opts.Tactics = v
		case "reuse":
			opts.Reuse = v
		case "solver":
			opts.NoSolver = !v
		case "boost":
			opts.NoBoost = !v
		}
		return
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return
	}
	switch key {
	case "level":
		opts.Level = v
	case "simulations":
		opts.Simulations = v
	case "movetimems":
		opts.TimeMs = v
	case "threads":
		opts.Threads = v
	}
}
