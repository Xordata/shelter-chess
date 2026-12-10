package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadINI(t *testing.T) {
	p := filepath.Join(t.TempDir(), "cfg.ini")
	os.WriteFile(p, []byte("# коммент\nnet = embedded  # инлайн-коммент\nsims=200\nBAD LINE\ntactics = false\n"), 0o644)
	cfg, warns, err := loadINI(p)
	if err != nil {
		t.Fatal(err)
	}
	if cfg["net"] != "embedded" || cfg["sims"] != "200" || cfg["tactics"] != "false" {
		t.Fatalf("cfg=%v", cfg)
	}
	if len(warns) != 1 {
		t.Fatalf("warns=%v", warns)
	}
	var w []string
	if iniInt(cfg, "sims", 11500, &w) != 200 || iniInt(cfg, "нет-такого", 7, &w) != 7 {
		t.Fatal("iniInt")
	}
	if iniBool(cfg, "tactics", true, &w) {
		t.Fatal("iniBool: ожидался false из cfg")
	}
	if len(w) != 0 {
		t.Fatalf("w=%v", w)
	}
	// отсутствующий файл — не ошибка
	cfg2, warns2, err2 := loadINI(filepath.Join(t.TempDir(), "none.ini"))
	if cfg2 != nil || warns2 != nil || err2 != nil {
		t.Fatalf("missing file: %v %v %v", cfg2, warns2, err2)
	}
}
