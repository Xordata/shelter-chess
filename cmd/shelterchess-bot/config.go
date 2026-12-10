package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// loadINI читает простейший конфиг key=value рядом с exe.
// Формат: строки `ключ = значение`, комментарии — с '#', регистр ключа не важен.
// Возвращает карту значений и предупреждения по битым строкам (файл отсутствует —
// не ошибка, а nil-карта).
func loadINI(path string) (map[string]string, []string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	m := map[string]string{}
	var warns []string
	for i, ln := range strings.Split(string(data), "\n") {
		if j := strings.IndexByte(ln, '#'); j >= 0 {
			ln = ln[:j]
		}
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		k, v, ok := strings.Cut(ln, "=")
		if !ok {
			warns = append(warns, "строка "+strconv.Itoa(i+1)+": нет '='")
			continue
		}
		m[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
	}
	return m, warns, nil
}

// iniStr/iniInt/iniBool — значения из cfg с фолбэком на дефолт; битое значение
// добавляет предупреждение, но не роняет движок (GUI не увидит панику).
func iniStr(cfg map[string]string, key, def string, warns *[]string) string {
	if v, ok := cfg[key]; ok {
		return v
	}
	return def
}

func iniInt(cfg map[string]string, key string, def int, warns *[]string) int {
	v, ok := cfg[key]
	if !ok || v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		*warns = append(*warns, key+"="+v+": не число")
		return def
	}
	return n
}

func iniBool(cfg map[string]string, key string, def bool, warns *[]string) bool {
	v, ok := cfg[key]
	if !ok || v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		*warns = append(*warns, key+"="+v+": не true/false")
		return def
	}
	return b
}

// exeDir — каталог исполняемого файла (для поиска ini и относительных путей net).
func exeDir() string {
	if ex, err := os.Executable(); err == nil {
		return filepath.Dir(ex)
	}
	return "."
}
