package board

// Clone — независимая копия позиции для параллельного поиска:
// массив Sq копируется по значению, hist — глубоко (иначе Make/Unmake
// двух воркеров пишется в один backing-массив).
func (b *Board) Clone() *Board {
	nb := *b
	nb.hist = append([]histEntry(nil), b.hist...)
	return &nb
}
