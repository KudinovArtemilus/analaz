package features

import (
	"math"

	"github.com/KudinovArtemilus/press-go/internal/shp"
)

// Признаки узлов, которые есть только у пресса 5: нижний выталкиватель (BEj), подушка
// ползуна (SCu), подъём ползуна. До этого у них были только максимумы (bej_speed_max,
// scu_force_max) и сырая статистика каналов, хотя в файле есть пары «задание — факт».
//
// Главный признак — «держит ли узел заданную скорость»: отношение фактической скорости к
// рассчитанной контроллером (calculated speed) на участке, где разгон закончен и рассчитанная
// скорость уже равна заданной. 1,00 — узел едет ровно как задано; падает ниже — насос, клапан
// или утечки не дают нужного расхода. Отношение, а не разность: заданная скорость меняется
// от программы к программе (подушка: 100 и 80 мм/с в одном цикле), отношение — нет.
//
// Аккумулятор подушки за цикл разряжается (≈240 → ≈55 бар) и заряжается заново; минимум
// и время зарядки показывают азот (предзаправку) и насос зарядки.

// SpeedRatioMinS — сколько секунд установившегося движения нужно, чтобы считать отношение скоростей.
const SpeedRatioMinS = 0.1

// Press5 — признаки узлов пресса 5; у других машин ничего не делает.
func Press5(f *shp.File, dt float64, out Features) {
	if !f.IsPress5() {
		return
	}
	ratio := func(key, act, calc, set string) {
		a, ok1 := f.Analog(act)
		c, ok2 := f.Analog(calc)
		s, ok3 := f.Analog(set)
		if ok1 && ok2 && ok3 {
			out[key] = speedRatio(a, c, s, int(math.Ceil(SpeedRatioMinS/dt)))
		}
	}
	ratio("slide_up_speed_ratio", "slide: speed [mm/s]", "slide:calculated speed up", "slide:set speeed up")
	ratio("bej_down_speed_ratio", "BEj:actual speed[mm/s]", "BEj:calculated speed down[mm/s]", "BEj:set speed down[mm/s]")
	ratio("bej_up_speed_ratio", "BEj:actual speed[mm/s]", "BEj:calculated speed up[mm/s]", "BEj:terget speed up[mm/s]")
	ratio("scu_speed_ratio", "SCu:actual speed[mm/s]", "SCu:calculated speed down[mm/s]", "SCu:target speed down[mm/s]")

	if p, ok := f.Analog("SCu:accu pressure[bar]"); ok {
		out["scu_accu_min"] = NanMin(p)
		out["scu_accu_max"] = NanMax(p)
		out["scu_accu_charge_s"] = chargeTime(p, dt)
	}
}

// speedRatio — медиана |факт| / медиана рассчитанной скорости по отсчётам, где задана скорость
// (set > 1) и разгон закончен (рассчитанная ≥ 98% заданной). NaN — таких отсчётов меньше minN.
func speedRatio(act, calc, set []float64, minN int) float64 {
	var a, c []float64
	for i := range act {
		if i >= len(calc) || i >= len(set) {
			break
		}
		if set[i] > 1 && calc[i] >= 0.98*set[i] && finite(act[i]) {
			a = append(a, math.Abs(act[i]))
			c = append(c, calc[i])
		}
	}
	if len(a) < max(minN, 2) {
		return math.NaN()
	}
	return NanMedian(a) / NanMedian(c)
}

// chargeTime — время зарядки аккумулятора после разряда: от 10% до 90% размаха (min…max)
// на подъёме после минимума. В начале файла аккумулятор обычно ещё заряжен с прошлого цикла,
// поэтому ищем подъём именно после минимума. NaN — размах меньше 20 бар (не разряжался)
// или до 90% он не дорос до конца файла.
func chargeTime(p []float64, dt float64) float64 {
	lo, hi := NanMin(p), NanMax(p)
	if !finite(lo) || hi-lo < 20 {
		return math.NaN()
	}
	p10, p90 := lo+0.1*(hi-lo), lo+0.9*(hi-lo)
	iMin := 0
	for i, v := range p {
		if v == lo {
			iMin = i
			break
		}
	}
	i90 := -1
	for i := iMin; i < len(p); i++ {
		if p[i] >= p90 {
			i90 = i
			break
		}
	}
	if i90 < 0 {
		return math.NaN()
	}
	i10 := i90
	for i10 > iMin && p[i10] > p10 {
		i10--
	}
	return float64(i90-i10) * dt
}
