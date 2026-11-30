package features

import (
	"math"
	"testing"

	"github.com/KudinovArtemilus/press-go/internal/shp"
)

// TestPress5Nodes — узлы пресса 5 на синтетическом файле: подушка держит 90% заданной
// скорости, аккумулятор подушки разряжается и заряжается; у пресса 10 этих признаков нет.
func TestPress5Nodes(t *testing.T) {
	names := []string{"slide: RV2 accu pressure[bar]", "slide total force [kN]",
		"SCu:actual speed[mm/s]", "SCu:calculated speed down[mm/s]", "SCu:target speed down[mm/s]", "SCu:accu pressure[bar]"}
	fn := func(ch int, x float64) float64 { // x — секунды, цикл 10 с
		moving := x >= 2 && x < 6
		switch ch {
		case 0:
			return 220
		case 1:
			return 40000 * math.Exp(-(x-5)*(x-5))
		case 2:
			if moving {
				return 90
			}
		case 3, 4:
			if moving {
				return 100
			}
		case 5: // заряжен → разряд до 55 к 6 с → зарядка до 240 за 6–8 с
			switch {
			case x < 2:
				return 240
			case x < 6:
				return 240 - (x-2)/4*185
			case x < 8:
				return 55 + (x-6)/2*185
			}
			return 240
		}
		return 0
	}
	f, err := shp.Parse(shp.SyntheticSignals([]string{"Y1", "Y2", "Y3", "Y4", "Y5", "Y6", "Y7", "Y8"}, names, fn, 10, 20))
	if err != nil {
		t.Fatal(err)
	}
	if !f.IsPress5() {
		t.Fatal("файл не узнан как пресс 5")
	}
	out := Compute(f)
	if v := out["scu_speed_ratio"]; math.Abs(v-0.9) > 1e-6 {
		t.Errorf("подушка: факт/задание %v, ждали 0.9", v)
	}
	if v := out["scu_accu_min"]; math.Abs(v-55) > 2 {
		t.Errorf("аккумулятор подушки, минимум %v", v)
	}
	if v := out["scu_accu_charge_s"]; math.Abs(v-1.6) > 0.05 { // 10%…90% от 2 с подъёма
		t.Errorf("время зарядки %v, ждали ~1.6", v)
	}
	if _, ok := out["bej_down_speed_ratio"]; ok {
		t.Error("каналов выталкивателя нет — признака быть не должно")
	}
	if out["feat_ver"] != Press5Version || Press5Version < 2 {
		t.Errorf("версия признаков %v", out["feat_ver"])
	}
}

func TestSpeedRatio(t *testing.T) {
	// разгон 0→100, потом держит 100 по заданию, а едет 90; торможение не считается
	var act, calc, set []float64
	for i := range 100 {
		s, c, a := 100.0, 0.0, 0.0
		switch {
		case i < 20:
			c, a = float64(i)*5, float64(i)*4
		case i < 80:
			c, a = 100, 90
		default:
			c, a = 100-float64(i-80)*5, 50
		}
		set, calc, act = append(set, s), append(calc, c), append(act, -a) // знак скорости не важен
	}
	if r := speedRatio(act, calc, set, 20); math.Abs(r-0.9) > 1e-9 {
		t.Errorf("отношение %v, ждали 0.9", r)
	}
	if r := speedRatio(act, calc, set, 100); !math.IsNaN(r) {
		t.Errorf("мало установившихся отсчётов — ждали NaN, получили %v", r)
	}
	if r := speedRatio(act, calc, make([]float64, 100), 5); !math.IsNaN(r) {
		t.Errorf("скорость не задана — ждали NaN, получили %v", r)
	}
}

func TestChargeTime(t *testing.T) {
	// заряжен с прошлого цикла (240), разряд до 55, зарядка 55→240 за 2 с (шаг 0,1 с)
	p := []float64{240, 240, 200, 150, 100, 55, 55, 55}
	for k := 1; k <= 20; k++ {
		p = append(p, 55+185*float64(k)/20)
	}
	p = append(p, 240, 240)
	got := chargeTime(p, 0.1)
	// 10% размаха = 73,5 бар (k=2), 90% = 221,5 бар (k=18): 16 отсчётов по 0,1 с
	if math.Abs(got-1.6) > 1e-9 {
		t.Errorf("время зарядки %v, ждали 1.6", got)
	}
	if !math.IsNaN(chargeTime([]float64{240, 235, 238, 240}, 0.1)) {
		t.Error("не разряжался — ждали NaN")
	}
	if !math.IsNaN(chargeTime([]float64{240, 100, 55, 80, 120}, 0.1)) {
		t.Error("не дозарядился до конца файла — ждали NaN")
	}
}
