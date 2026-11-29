package analyze

import (
	"math"
	"slices"
	"testing"
	"time"
)

// Дренаж MD5 ровно 0 во всех циклах: в анализ он не попадает (постоянный признак),
// но в группе «Дренаж корпусов» его линия должна быть — рядом с соседями видно,
// что датчик мёртв. Нормы у него нет: σ-линия пустая.
func TestGroupDataFlatFeature(t *testing.T) {
	n := 48
	times := everyMin(n, time.Hour)
	cols := []col{}
	for k := 1; k <= 6; k++ {
		x := make([]float64, n)
		for i := range x {
			if k != 5 {
				x[i] = 0.5 + 0.01*float64(i%3)
			}
		}
		cols = append(cols, col{"casedrain_md" + string(rune('0'+k)) + "_mean", x})
	}
	P := testSet(times, cols...)
	eng := []string{"casedrain_md1_mean", "casedrain_md2_mean", "casedrain_md3_mean", "casedrain_md4_mean", "casedrain_md6_mean"}
	r := &Result{Prod: P, Cols: Columns{Eng: eng}, Bins: Resample(P, eng)}
	for _, f := range eng {
		r.Norms = append(r.Norms, Norm{Feature: f, Median: 0.5, Sigma: 0.01})
	}

	for _, g := range r.GroupData() {
		if g.Title != "Дренаж корпусов насосов MD1–MD6" {
			continue
		}
		k := slices.Index(g.Feats, "casedrain_md5_mean")
		if k < 0 || len(g.Feats) != 6 {
			t.Fatalf("в группе %v — нет MD5", g.Feats)
		}
		if !g.Flat[k] || g.Flat[0] || slices.ContainsFunc(g.Val[k], func(v float64) bool { return v != 0 }) {
			t.Errorf("MD5: flat %v, значения %v", g.Flat[k], g.Val[k])
		}
		if !math.IsNaN(g.Z[k][0]) || math.IsNaN(g.Z[0][0]) {
			t.Errorf("σ: MD5 %v, MD1 %v", g.Z[k][0], g.Z[0][0])
		}
		return
	}
	t.Fatal("нет группы дренажей")
}
