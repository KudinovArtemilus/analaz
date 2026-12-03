package analyze

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// Дискретные сигналы: «повторяемость цикла».
//
// Станок в автомате повторяет одну и ту же последовательность: клапан ползуна включается один
// раз за цикл, концевик срабатывает два раза, и так из цикла в цикл. Для каждого дискретного
// канала в таблице уже есть число включений за цикл (d012_…__rises, фронты 0→1). Если канал
// в базовом периоде почти всегда (≥ 95% циклов) включается одинаковое число раз, это его
// «обычно». Цикл, где он включился иначе (2 раза вместо 1, ни разу, 30 раз — дребезг),
// — нарушение повторяемости. Каналы, у которых числа включений и в норме гуляют (watchdog,
// интегратор регулятора), сюда не попадают: для них «обычно» нет.
//
// Пересчитывать таблицы не нужно: число включений считается для всех машин с первой версии.

// DigRegularShare — какая доля базовых циклов должна иметь одно и то же число включений,
// чтобы у канала было «обычно».
const DigRegularShare = 0.95

// DigMinBase — меньше стольких рабочих циклов — «обычно» не определяем.
const DigMinBase = 30

// DigChatter — на сколько включений больше обычного считать дребезгом / миганием.
const DigChatter = 5

var reDigRises = regexp.MustCompile(`^d\d{3}_.+__rises$`)

// DigIssue — дискретный канал, который в части циклов включался не так, как обычно.
type DigIssue struct {
	Feature string      // d012_…__rises
	Usual   int         // обычно включений за цикл
	Share   float64     // в какой доле рабочих циклов было «обычно»
	Odd     []int       // строки r.Prod, где иначе (по времени)
	Values  map[int]int // число включений → сколько таких циклов (только «иначе»)
	Chatter bool        // было на DigChatter и больше включений сверх обычного
}

// Other — «2 раза — 5 циклов, ни разу — 2» (сначала частые).
func (d DigIssue) Other() string {
	type kv struct{ v, n int }
	var xs []kv
	for v, n := range d.Values {
		xs = append(xs, kv{v, n})
	}
	sort.Slice(xs, func(i, j int) bool { return xs[i].n > xs[j].n || xs[i].n == xs[j].n && xs[i].v < xs[j].v })
	var parts []string
	for _, x := range xs {
		parts = append(parts, Times(x.v)+" — "+CyclesN(x.n))
	}
	return strings.Join(parts, ", ")
}

// Times — «ни разу», «1 раз», «2 раза», «5 раз».
func Times(n int) string {
	if n == 0 {
		return "ни разу"
	}
	return fmt.Sprintf("%d %s", n, plural(n, "раз", "раза", "раз"))
}

func plural(n int, one, few, many string) string {
	n = n % 100
	switch {
	case n >= 11 && n <= 14:
		return many
	case n%10 == 1:
		return one
	case n%10 >= 2 && n%10 <= 4:
		return few
	}
	return many
}

// DigitalIssues — каналы с нарушенной повторяемостью среди рабочих циклов r.Prod.
// Сначала каналы, у которых больше всего таких циклов.
func (r *Result) DigitalIssues() []DigIssue {
	P := r.Prod
	if P == nil || P.Len() < DigMinBase {
		return nil
	}
	var out []DigIssue
	for _, c := range P.Cols {
		if !reDigRises.MatchString(c) {
			continue
		}
		usual, share, ok := modeShare(P.Col(c))
		if !ok || share < DigRegularShare {
			continue
		}
		x := P.Col(c)
		is := DigIssue{Feature: c, Usual: usual, Share: share, Values: map[int]int{}}
		for i, v := range x {
			if math.IsNaN(v) || int(v) == usual {
				continue
			}
			is.Odd = append(is.Odd, i)
			is.Values[int(v)]++
			if int(v) >= usual+DigChatter {
				is.Chatter = true
			}
		}
		if len(is.Odd) > 0 {
			out = append(out, is)
		}
	}
	slices.SortStableFunc(out, func(a, b DigIssue) int { return len(b.Odd) - len(a.Odd) })
	return out
}

// modeShare — самое частое целое значение и его доля среди не-NaN; ok=false — значений нет.
func modeShare(x []float64) (mode int, share float64, ok bool) {
	cnt, n := map[int]int{}, 0
	for _, v := range x {
		if !math.IsNaN(v) {
			cnt[int(v)]++
			n++
		}
	}
	if n == 0 {
		return 0, 0, false
	}
	best := -1
	for v, k := range cnt {
		if k > best || k == best && v < mode {
			mode, best = v, k
		}
	}
	return mode, float64(best) / float64(n), true
}

// DigFinding — одна находка: каналы, которые вели себя не как обычно в одних и тех же циклах
// (сигналы одного шага обычно «выпадают» вместе — это одна находка, а не двадцать).
type DigFinding struct {
	Issues []DigIssue // каналы; Odd у них почти одинаковые (≥ DigSameCycles)
	Odd    []int      // строки r.Prod — у первого (самого частого) канала
}

// DigSameCycles — насколько совпадающие циклы (мера Жаккара) делают каналы одной находкой.
const DigSameCycles = 0.9

// DigitalFindings — нарушения повторяемости дискретных сигналов, сгруппированные по циклам.
func (r *Result) DigitalFindings() []DigFinding {
	var out []DigFinding
	for _, is := range r.DigitalIssues() { // уже по убыванию числа циклов
		joined := false
		for k := range out {
			if jaccard(out[k].Odd, is.Odd) >= DigSameCycles {
				out[k].Issues = append(out[k].Issues, is)
				joined = true
				break
			}
		}
		if !joined {
			out = append(out, DigFinding{Issues: []DigIssue{is}, Odd: is.Odd})
		}
	}
	return out
}

// jaccard — |a∩b| / |a∪b| для отсортированных строк.
func jaccard(a, b []int) float64 {
	i, j, inter := 0, 0, 0
	for i < len(a) && j < len(b) {
		switch {
		case a[i] == b[j]:
			inter++
			i++
			j++
		case a[i] < b[j]:
			i++
		default:
			j++
		}
	}
	union := len(a) + len(b) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

// CyclesN — «1 цикл», «4 цикла», «15 циклов».
func CyclesN(n int) string {
	return fmt.Sprintf("%d %s", n, plural(n, "цикл", "цикла", "циклов"))
}
