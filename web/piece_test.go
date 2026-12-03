package web

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/KudinovArtemilus/press-go/internal/batch"
	"github.com/KudinovArtemilus/press-go/internal/features"
)

func TestPiecePage(t *testing.T) {
	dir := t.TempDir()
	writeTable(t, dir)
	s, err := New(t.TempDir(), time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.EnableAnalysis(dir, ""); err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	body := func(url string) string {
		t.Helper()
		rec := do(h, "GET", url, nil, false, nil)
		if rec.Code != 200 {
			t.Fatalf("%s: код %d", url, rec.Code)
		}
		return rec.Body.String()
	}
	// заготовка 100042 — 43-й цикл OP1, плавка 504
	b := body("/piece?n=100042")
	for _, want := range []string{"Заготовка 100042", `href="/piece?h=504"`, "этот цикл", "норма"} {
		if !strings.Contains(b, want) {
			t.Errorf("паспорт: нет %q", want)
		}
	}
	// плавка 504 — 10 заготовок (100040…100049), у каждой есть цикл на OP1
	b = body("/piece?h=504")
	if !strings.Contains(b, "Плавка 504: заготовок 10") || strings.Count(b, `href="/piece?n=1000`) != 10 {
		t.Errorf("плавка: %.400s", b[strings.Index(b, "Плавка"):])
	}
	if b := body("/piece?n=999"); !strings.Contains(b, "цикла этой заготовки в таблице признаков нет") {
		t.Errorf("нет такой заготовки — должно быть сказано прямо")
	}
	if b := body("/piece?n=abc"); !strings.Contains(b, "целое число") {
		t.Errorf("мусор в номере")
	}
	if b := body("/piece"); !strings.Contains(b, `name="n"`) {
		t.Errorf("пустая страница без формы поиска")
	}
}

// Пресс 5 (OP4) без номеров заготовок: цикл находится по времени — через обычный интервал
// после цикла заготовки на предыдущей операции (здесь OP1 из writeTable: циклы через 72 мин).
func TestPiecePageByTime(t *testing.T) {
	dir := t.TempDir()
	writeTable(t, dir)
	tb := batch.NewTable()
	t0 := time.Date(2026, 11, 1, 0, 0, 57, 0, time.UTC) // через 57 с после каждого цикла OP1
	for i := range 80 {
		if i == 50 {
			continue // заготовку 100050 сняли с линии
		}
		f := features.Features{"dt_ms": 5, "force_max_kN": 25000, "hp_min": 274}
		tm := t0.Add(time.Duration(i) * 72 * time.Minute).Format("2006-01-02 15:04:05")
		tb.Add(fmt.Sprintf(`D:\ring\ring_OP4_%03d.shp`, i), "OP4", tm, f)
	}
	if err := tb.WriteCSVGz(filepath.Join(dir, "features_OP4.csv.gz")); err != nil {
		t.Fatal(err)
	}
	s, _ := New(t.TempDir(), time.UTC)
	s.EnableAnalysis(dir, "")
	b := strings.Join(strings.Fields(do(s.Handler(), "GET", "/piece?n=100042", nil, false, nil).Body.String()), " ")
	for _, want := range []string{"в записях этой операции номера заготовки нет",
		"Цикл найден по времени: через 57 с после её цикла на OP1 (обычный интервал OP1 → OP4 — 57 с)", "03.11.2026 02:24:57", "ring_OP4_042.shp"} {
		if !strings.Contains(b, want) {
			i := strings.Index(b, "<h3>OP4")
			t.Errorf("OP4 по времени: нет %q\n%.800s", want, b[max(0, i):])
		}
	}
	b = strings.Join(strings.Fields(do(s.Handler(), "GET", "/piece?n=100050", nil, false, nil).Body.String()), " ")
	if !strings.Contains(b, "по времени не найден: после её цикла на OP1") {
		i := strings.Index(b, "<h3>OP4")
		t.Errorf("снятая заготовка: %.600s", b[max(0, i):])
	}
}
