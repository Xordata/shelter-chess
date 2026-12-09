package uci

import (
	"strings"
	"testing"

	"github.com/Xordata/shelter-chess/internal/engine"
)

func TestLockedIgnoresSetoption(t *testing.T) {
	opts := engine.Options{Level: 5, Tactics: false, Locked: map[string]bool{"level": true}}
	applyOption(&opts, strings.Fields("setoption name Level value 1"))
	if opts.Level != 5 {
		t.Errorf("Locked не защитил Level: %d", opts.Level)
	}
	applyOption(&opts, strings.Fields("setoption name Tactics value true"))
	if !opts.Tactics {
		t.Errorf("незакрынная опция не применилась")
	}
}
