package web

import (
	"math"
	"testing"

	"github.com/KudinovArtemilus/press-go/internal/shp"
)

func TestAssessSignal(t *testing.T) {
	nan, inf := float32(math.NaN()), float32(math.Inf(1))
	cases := []struct {
		name string
		in   []float32
		want SignalKind
	}{
		{"меняется", []float32{0.5, 0.48, 0.52}, SignalOK},
		{"ровно ноль — как MD5", []float32{0, 0, 0, 0}, SignalNoSignal},
		{"уставка", []float32{315.588, 315.588}, SignalConst},
		{"часть мусора", []float32{1, nan, 2, 3e12}, SignalFaulty},
		{"только мусор", []float32{nan, inf}, SignalEmpty},
	}
	for _, c := range cases {
		got := assessSignal(c.in)
		if got.Kind != c.want {
			t.Errorf("%s: получили %v, ждали %v", c.name, got.Kind, c.want)
		}
	}
	if assessSignal([]float32{5, 5}).Problem() {
		t.Error("ненулевая константа (уставка) — не проблема")
	}
}

func TestPeers(t *testing.T) {
	names := []string{
		"Oildr: MD1 Casedrain Pressure", "Oildr: MD2 Casedrain Pressure", "Oildr: MD5 Casedrain Pressure",
		"hyd:service sensor 1", "hyd:service sensor 2",
	}
	sig := []Signal{
		{Kind: SignalOK}, {Kind: SignalOK}, {Kind: SignalNoSignal}, // MD5 мёртв на фоне живых соседей
		{Kind: SignalNoSignal}, {Kind: SignalNoSignal}, // сервисные датчики не используются вовсе
	}
	markPeers(names, sig)
	if !sig[2].Problem() || sig[2].Label() != "нет сигнала: 0 весь цикл, а у однотипных есть (MD1, MD2)" {
		t.Errorf("MD5: %v / %q", sig[2].Problem(), sig[2].Label())
	}
	if sig[3].Problem() || sig[4].Problem() {
		t.Error("ноль у всех однотипных — это неиспользуемые каналы, а не неисправность")
	}
}

// Пресс 5: насосов 4–6 у него нет — их ровный ноль не «нет сигнала», а «нет у этой машины»,
// и в «Проблемы сигнала» они не попадают. Насос 1.1 с нулём на фоне живого 2.1 — по-прежнему проблема.
func TestGroupChannelsAbsent(t *testing.T) {
	names := []string{"slide: RV2 accu pressure[bar]", "slide total force [kN]", "Pump 1.1 setPivoting",
		"Pump 2.1 setPivoting", "Pump 4.1 setPivoting"}
	fn := func(ch int, x float64) float64 {
		switch ch {
		case 0:
			return 220
		case 1, 3:
			return 1000 * x
		}
		return 0 // 1.1 — мёртвый, 4.1 — его у пресса 5 нет
	}
	f, err := shp.Parse(shp.SyntheticSignals([]string{"Y1", "Y2", "Y3", "Y4", "Y5", "Y6", "Y7", "Y8"}, names, fn, 2, 20))
	if err != nil {
		t.Fatal(err)
	}
	if !f.IsPress5() {
		t.Fatal("файл не узнан как пресс 5")
	}
	_, problems := groupChannels(f, nil, func(s string) string { return s })
	if len(problems) != 1 || problems[0].Name != "Pump 1.1 setPivoting" {
		var got []string
		for _, p := range problems {
			got = append(got, p.Name+": "+p.Signal.Label())
		}
		t.Errorf("проблемы: %v, ждали только Pump 1.1", got)
	}
	if s := (Signal{Kind: SignalAbsent}); s.Problem() || s.Label() != "нет у этой машины" || s.Class() != "sig-const" {
		t.Errorf("отсутствующий канал: %v %q %q", s.Problem(), s.Label(), s.Class())
	}
}
