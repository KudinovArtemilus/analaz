package analyze

import (
	"testing"
	"time"
)

// Пресс 5 (OP4) без номеров заготовок: цикл заготовки — через обычный интервал после её цикла
// на КПС (OP3), и только если связь взаимная. Пропущенная заготовка (сняли с линии) — «не найдено».
func TestPieceByTime(t *testing.T) {
	t0 := time.Date(2026, 11, 23, 13, 0, 0, 0, time.UTC)
	var op3, op4 []time.Time
	for i := range 30 {
		at := t0.Add(time.Duration(i) * 87 * time.Second)
		op3 = append(op3, at)
		if i == 20 {
			continue // заготовку 20 сняли с линии после КПС
		}
		op4 = append(op4, at.Add(57*time.Second+time.Duration(i%3)*time.Second))
	}
	r := &Result{All: testSet(op4, col{"force_max_kN", make([]float64, len(op4))})}
	r.Prod = testSet(nil) // рабочих нет — паспорт без сравнения с нормой
	if r.HasPieces() {
		t.Fatal("номеров нет, а HasPieces = true")
	}
	lag, ok := r.PieceLag(op3)
	if !ok || lag < 57*time.Second || lag > 59*time.Second {
		t.Fatalf("интервал %v %v, ждали ~58 с", lag, ok)
	}
	c, _, ok := r.PieceByTime(op3[10], op3)
	if !ok || !c.Time.Equal(op4[10]) {
		t.Errorf("заготовка 10: %v %v, ждали %v", c.Time, ok, op4[10])
	}
	if c, _, ok := r.PieceByTime(op3[20], op3); ok {
		t.Errorf("заготовку 20 сняли с линии, а нашёлся цикл %v", c.Time)
	}
	// мало пар — интервал не оцениваем
	r2 := &Result{All: testSet(op4[:5])}
	if _, ok := r2.PieceLag(op3); ok {
		t.Error("5 пар — ждали «мало»")
	}
}
