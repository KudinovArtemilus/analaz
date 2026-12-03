package analyze

import (
	"math"
	"sort"
	"time"
)

// И3 — паспорт заготовки: что было с конкретной деталью на этой операции.
//
// Номер заготовки берётся из ИМЕНИ ФАЙЛА (fn_piece, fn_heat: 26.169197.067563_OP1_…),
// а не из канала слежения PartTracking_PieceId_Consecutiv (piece_id). Проверено на таблицах
// OP1/OP2: в паре «ход штампа N на OP1 → ход N+1 на OP2 через ~40 с» номер в имени совпал
// 21 из 21, а канал слежения в записи OP1 к концу цикла уже переключается на СЛЕДУЮЩУЮ
// заготовку (piece_id = максимум за запись — в 64% случаев номер следующей).

// PieceCycle — цикл одной заготовки на операции.
type PieceCycle struct {
	Piece, Heat int
	Time        time.Time
	File        string
	Production  bool     // рабочий цикл (усилие > порога); нерабочий — без сравнения с нормой
	Anomalous   bool     // попал в аномальные (выброс относительно соседних циклов)
	Score       float64  // сила аномалии (как в списке аномальных); NaN — не считалась
	Reasons     []Reason // до 5 признаков, сильнее всего отличающихся от соседних циклов
	Key         []PieceValue
	Run         *OffRun // отрезок работы вне нормы, в который попал цикл (nil — в норме или отрезка нет)
}

// PieceValue — ключевой показатель цикла против нормы.
type PieceValue struct {
	Feature string
	Value   float64
	Norm    float64
	Z       float64 // σ от нормы (NaN — нормы нет)
}

// PieceKey — ключевые показатели паспорта: те же, что в таблице суток (KEY в daily.py).
var PieceKey = DailyKey

// Piece — циклы заготовки n на этой операции (обычно один). nil — такой нет.
func (r *Result) Piece(n int) []PieceCycle {
	return r.piecesWhere(func(piece, _ int) bool { return piece == n })
}

// Heat — все циклы заготовок плавки h на этой операции, по времени.
func (r *Result) Heat(h int) []PieceCycle {
	return r.piecesWhere(func(_, heat int) bool { return heat == h })
}

func (r *Result) piecesWhere(match func(piece, heat int) bool) []PieceCycle {
	all := r.All
	fp, fh := all.Col("fn_piece"), all.Col("fn_heat")
	if fp == nil {
		return nil
	}
	prodIdx := prodIdx2(r)
	var runs []OffRun
	var out []PieceCycle
	for i := range all.Times {
		piece, heat := toInt(fp[i]), -1
		if fh != nil {
			heat = toInt(fh[i])
		}
		if piece < 0 || !match(piece, heat) {
			continue
		}
		out = append(out, r.cycleAt(i, piece, heat, prodIdx, &runs))
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Time.Before(out[b].Time) })
	return out
}

// prodKey — цикл в r.Prod: время и файл вместе (одного имени мало: в тестах и при сбоях имена пустые).
type prodKey struct {
	t time.Time
	f string
}

// prodIdx2 — номер рабочего цикла по времени и файлу: аномалии и признаки посчитаны по рабочим циклам.
func prodIdx2(r *Result) map[prodKey]int {
	m := make(map[prodKey]int, r.Prod.Len())
	for i, f := range r.Prod.File {
		m[prodKey{r.Prod.Times[i], f}] = i
	}
	return m
}

// cycleAt — паспорт цикла строки i таблицы r.All. runs — кэш отрезков вне нормы (считается один раз).
func (r *Result) cycleAt(i, piece, heat int, prodIdx map[prodKey]int, runs *[]OffRun) PieceCycle {
	all := r.All
	c := PieceCycle{Piece: piece, Heat: heat, Time: all.Times[i], File: all.File[i], Score: math.NaN()}
	if j, ok := prodIdx[prodKey{all.Times[i], all.File[i]}]; ok {
		c.Production = true
		c.Score = r.Anom.Score[j]
		c.Anomalous = r.Anom.Flag[j]
		c.Reasons = r.Anom.Explain(r.Prod, r.SigEng, j, AnomTopK, r.Opts.Z)
		for _, f := range PieceKey {
			col := r.Prod.Col(f)
			if col == nil {
				continue
			}
			pv := PieceValue{Feature: f, Value: col[j], Norm: math.NaN(), Z: math.NaN()}
			if k := indexOf(r.Cols.Eng, f); k >= 0 {
				pv.Norm = r.Norms[k].Median
				pv.Z = (col[j] - pv.Norm) / r.Norms[k].Sigma
			}
			c.Key = append(c.Key, pv)
		}
		if *runs == nil {
			*runs = r.OffRuns()
		}
		for k := range *runs {
			if len((*runs)[k].Off) > 0 && !c.Time.Before((*runs)[k].From) && !c.Time.After((*runs)[k].To) {
				c.Run = &(*runs)[k]
			}
		}
	}
	return c
}

// HasPieces — в таблице операции есть номера заготовок (из имени файла). У пресса 5 их нет:
// его регистратор пишет кольцо old01.shp…, номера в имени нет.
func (r *Result) HasPieces() bool {
	for _, v := range r.All.Col("fn_piece") {
		if toInt(v) >= 0 {
			return true
		}
	}
	return false
}

// Связь по времени — для операции без номеров заготовок (OP4, пресс 5).
// Заготовка идёт по линии в одном порядке: после КПС (OP3) — пресс 5 (OP4), и между ними
// почти постоянный интервал (на данных 23.11 — 56–60 с). Цикл заготовки на OP4 — тот, что
// пришёл через обычный интервал после её цикла на OP3, и только если связь взаимная:
// от этого цикла OP4 назад на тот же интервал ближайший цикл OP3 — именно её. Если заготовку
// сняли с линии или она пролежала в накопителе, связь не находится — лучше «не найдено»,
// чем чужой цикл.

// PieceLinkMin — меньше стольких пар «предыдущая операция → эта» — интервал не оцениваем.
const PieceLinkMin = 10

// PieceLinkMax — интервал дольше этого — не «следующая операция», а пауза линии.
const PieceLinkMax = 15 * time.Minute

// PieceLag — обычный интервал от цикла предыдущей операции (prev — времена её циклов,
// по возрастанию) до цикла этой: медиана по циклам этой операции. ok=false — пар мало.
func (r *Result) PieceLag(prev []time.Time) (time.Duration, bool) {
	var d []float64
	for _, t := range r.All.Times {
		k := sort.Search(len(prev), func(i int) bool { return !prev[i].Before(t) }) - 1
		if k < 0 {
			continue
		}
		if g := t.Sub(prev[k]); g > 0 && g < PieceLinkMax {
			d = append(d, g.Seconds())
		}
	}
	if len(d) < PieceLinkMin {
		return 0, false
	}
	return time.Duration(NanMedian(d) * float64(time.Second)), true
}

// PieceByTime — цикл заготовки на этой операции по времени её цикла на предыдущей (at; prev —
// времена всех циклов предыдущей операции, по возрастанию). ok=false — связь не найдена.
func (r *Result) PieceByTime(at time.Time, prev []time.Time) (c PieceCycle, lag time.Duration, ok bool) {
	lag, ok = r.PieceLag(prev)
	if !ok {
		return c, 0, false
	}
	tol := max(20*time.Second, lag*3/10)
	nearest := func(ts []time.Time, want time.Time) (int, time.Duration) {
		best, bd := -1, time.Duration(math.MaxInt64)
		for i, t := range ts {
			if d := absDur(t.Sub(want)); d < bd {
				best, bd = i, d
			}
		}
		return best, bd
	}
	i, d := nearest(r.All.Times, at.Add(lag))
	if i < 0 || d > tol {
		return c, lag, false
	}
	if k, _ := nearest(prev, r.All.Times[i].Add(-lag)); k < 0 || !prev[k].Equal(at) {
		return c, lag, false // этот цикл ближе к другой заготовке
	}
	var runs []OffRun
	return r.cycleAt(i, -1, -1, prodIdx2(r), &runs), lag, true
}

func absDur(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

// toInt — номер из таблицы (float64) в int; NaN и дробные — −1.
func toInt(v float64) int {
	if math.IsNaN(v) || v != math.Trunc(v) || v < 0 || v > math.MaxInt32 {
		return -1
	}
	return int(v)
}
