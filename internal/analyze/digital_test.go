package analyze

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"
)

func TestDigitalFindings(t *testing.T) {
	n := 100
	valve, step, step2, wd, contact, off := make([]float64, n), make([]float64, n), make([]float64, n),
		make([]float64, n), make([]float64, n), make([]float64, n)
	rnd := rand.New(rand.NewPCG(1, 2))
	for i := range n {
		valve[i], step[i], step2[i], wd[i] = 1, 1, 1, float64(80+rnd.IntN(10))
	}
	valve[10], valve[20], valve[30] = 2, 2, 0 // клапан: 2 раза в двух циклах, ни разу — в одном
	step[10], step[20], step2[10], step2[20] = 0, 0, 0, 0
	contact[50] = 30 // дребезг
	P := testSet(everyMin(n, time.Minute), col{"d001_valve__rises", valve}, col{"d002_step__rises", step},
		col{"d003_step2__rises", step2}, col{"d004_watchdog__rises", wd}, col{"d005_contact__rises", contact},
		col{"d006_off__rises", off}, col{"d001_valve__on", valve}, col{"force_max_kN", valve})
	r := &Result{Prod: P}

	fs := r.DigitalFindings()
	if len(fs) != 3 {
		for _, f := range fs {
			t.Logf("%v: %v", f.Odd, f.Issues)
		}
		t.Fatalf("находок %d, ждали 3: клапан; шаг (2 сигнала вместе); дребезг контакта", len(fs))
	}
	// клапан — 3 цикла, первым; шаг — 2 сигнала в одних циклах (с клапаном совпадают 2 из 3 — отдельно)
	if v := fs[0]; v.Issues[0].Feature != "d001_valve__rises" || len(v.Odd) != 3 ||
		v.Issues[0].Usual != 1 || v.Issues[0].Other() != "2 раза — 2 цикла, ни разу — 1 цикл" {
		t.Errorf("клапан: %+v, %q", v, v.Issues[0].Other())
	}
	if v := fs[1]; len(v.Issues) != 2 || !slices.Equal(v.Odd, []int{10, 20}) {
		t.Errorf("шаг: %+v", v)
	}
	if v := fs[2]; v.Issues[0].Feature != "d005_contact__rises" || !v.Issues[0].Chatter || v.Issues[0].Other() != "30 раз — 1 цикл" {
		t.Errorf("дребезг: %+v", v.Issues[0])
	}
	for _, f := range fs {
		for _, is := range f.Issues {
			if is.Feature == "d004_watchdog__rises" || is.Feature == "d006_off__rises" {
				t.Errorf("лишний канал %s: watchdog нерегулярен, off никогда не менялся", is.Feature)
			}
		}
	}

	// мало циклов — «обычно» не определяем
	if fs := (&Result{Prod: P.Rows(rangeIdx(0, 20))}).DigitalFindings(); fs != nil {
		t.Errorf("20 циклов: %v", fs)
	}
}

func TestTimesAndCycles(t *testing.T) {
	for n, want := range map[int]string{0: "ни разу", 1: "1 раз", 2: "2 раза", 5: "5 раз", 11: "11 раз", 21: "21 раз", 22: "22 раза"} {
		if got := Times(n); got != want {
			t.Errorf("Times(%d) = %q, ждали %q", n, got, want)
		}
	}
	for n, want := range map[int]string{1: "1 цикл", 3: "3 цикла", 5: "5 циклов", 12: "12 циклов", 21: "21 цикл", 104: "104 цикла"} {
		if got := CyclesN(n); got != want {
			t.Errorf("CyclesN(%d) = %q, ждали %q", n, got, want)
		}
	}
}
