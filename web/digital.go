package web

import (
	"strings"
	"time"

	"github.com/KudinovArtemilus/press-go/internal/analyze"
)

// Дискретные сигналы: нарушения повторяемости цикла (analyze/digital.go) — для страницы
// «Анализ» и отчёта. Одна находка — каналы, которые «выпали» в одних и тех же циклах.

const (
	digMaxFindings = 15 // находок на странице «Анализ»
	digMaxSignals  = 6  // сигналов в одной находке (остальные — «и ещё N»)
	digReportMax   = 5  // находок по машине в отчёте
	digMaxLinked   = 12 // сигналов находки в ссылке на цикл
)

type digSig struct{ Name, Usual, Other string }

type digView struct {
	Cycles      int      // в скольких рабочих циклах (или циклах периода — в отчёте)
	CyclesText  string   // «4 цикла»
	Pct         float64  // доля от рабочих циклов, %
	Chatter     bool     // дребезг: на 5 и больше включений сверх обычного
	First, Last string   // когда впервые и в последний раз
	Open        string   // последний такой цикл — открыть
	Feats       []string // признаки сигналов находки — в ссылку: на странице цикла они сверху и выделены
	Signals     []digSig
	More        int // сигналов сверх показанных
}

// digName — имя канала без «[кол-во включений]».
func (s *Server) digName(f string) string {
	return strings.TrimSuffix(s.human(f), " [кол-во включений]")
}

// digViews — находки по рабочим циклам res.Prod; inPeriod (может быть nil) оставляет только
// циклы периода — для отчёта.
func (s *Server) digViews(res *analyze.Result, inPeriod func(time.Time) bool, limit int) []digView {
	P := res.Prod
	var out []digView
	for _, f := range res.DigitalFindings() {
		var rows []int
		for _, i := range f.Odd {
			if inPeriod == nil || inPeriod(P.Times[i]) {
				rows = append(rows, i)
			}
		}
		if len(rows) == 0 {
			continue
		}
		total := P.Len()
		if inPeriod != nil {
			total = 0
			for _, t := range P.Times {
				if inPeriod(t) {
					total++
				}
			}
		}
		first, last := rows[0], rows[len(rows)-1]
		v := digView{Cycles: len(rows), CyclesText: analyze.CyclesN(len(rows)), Pct: 100 * float64(len(rows)) / float64(max(total, 1)),
			First: P.Times[first].Format("02.01 15:04"), Last: P.Times[last].Format("02.01 15:04"),
			Open: s.relData(P.File[last])}
		for k, is := range f.Issues {
			v.Chatter = v.Chatter || is.Chatter
			if k < digMaxLinked {
				v.Feats = append(v.Feats, is.Feature)
			}
			if k < digMaxSignals {
				v.Signals = append(v.Signals, digSig{s.digName(is.Feature), analyze.Times(is.Usual), is.Other()})
			}
		}
		v.More = max(0, len(f.Issues)-digMaxSignals)
		out = append(out, v)
		if len(out) == limit {
			break
		}
	}
	return out
}
