// Package uci — цикл протокола UCI (stdin/stdout).
// Реализован минимальный, но честный набор команд, чтобы любого
// UCI-клиента можно было подключать с первого дня.
package uci

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/Xordata/shelter-chess/internal/engine"
)

const startFEN = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"

// Run читает UCI-команды из in и пишет ответы в out до quit или EOF.
func Run(in io.Reader, out io.Writer, eng engine.Engine) error {
	sc := bufio.NewScanner(in)
	bw := bufio.NewWriter(out)
	w := func(s string) {
		fmt.Fprintln(bw, s)
		bw.Flush()
	}
	fen := startFEN
	opts := engine.Options{Level: 3, TimeMs: 500}
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) == 0 {
			continue
		}
		switch fields[0] {
		case "uci":
			w("id name Shelter Chess 0.1.0")
			w("id author Xordata")
			w("option name Level spin default 3 min 1 max 5")
			w("option name Simulations spin default 0 min 0 max 10000")
			w("option name MoveTimeMs spin default 500 min 10 max 60000")
			w("uciok")
		case "isready":
			w("readyok")
		case "setoption":
			applyOption(&opts, fields)
		case "ucinewgame":
			fen = startFEN
		case "position":
			fen = parsePosition(fields)
			// TODO: проигрывать moves после появления генератора ходов.
		case "go":
			mv, err := eng.Move(fen, opts)
			if err != nil {
				w("info string " + err.Error())
				mv = "(none)"
			}
			w("bestmove " + mv)
		case "quit":
			return nil
		}
	}
	return sc.Err()
}

// parsePosition разбирает `position [fen <fen...> | startpos] [moves ...]`.
// Список moves пока игнорируется (нет генератора), FEN запоминается.
func parsePosition(fields []string) string {
	if len(fields) > 1 && fields[1] == "fen" {
		parts := make([]string, 0, 6)
		for _, f := range fields[2:] {
			if f == "moves" {
				break
			}
			parts = append(parts, f)
		}
		if len(parts) >= 4 {
			return strings.Join(parts, " ")
		}
	}
	return startFEN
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
	v, err := strconv.Atoi(fields[valIdx])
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
	}
}
