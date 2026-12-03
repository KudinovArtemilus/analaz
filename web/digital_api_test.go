package web

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/KudinovArtemilus/press-go/internal/shp"
)

// /api/digital: сигналы из находки «не как обычно» (&feat=d…__rises) идут первыми и
// показываются, даже если в этом цикле не включались, — это и есть находка.
func TestDigitalFocus(t *testing.T) {
	dir := t.TempDir()
	dig := []string{"Y0", "Y1", "Y2", "Y3", "Y4", "Y5", "Y6", "Y7"}
	// SyntheticSignals: все биты всегда 0; Synthetic: бит ch включён в отсчётах, где (s+ch) чётное
	os.WriteFile(filepath.Join(dir, "quiet.shp"), shp.SyntheticSignals(dig, []string{"hp"}, func(int, float64) float64 { return 1 }, 1, 20), 0o644)
	os.WriteFile(filepath.Join(dir, "busy.shp"), shp.Synthetic(dig, []string{"hp"}, 20, 0), 0o644)
	s, _ := New(dir, time.UTC)
	h := s.Handler()
	api := func(q string) []digitalJSON {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/digital?"+q, nil))
		var out []digitalJSON
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("%s: %v %s", q, err, rec.Body.String())
		}
		return out
	}

	if out := api("f=quiet.shp"); len(out) != 0 {
		t.Errorf("тихий цикл без feat: %+v", out)
	}
	// Y3 «обычно 1 раз», а в этом цикле ни разу: строка есть, пустая, выделена
	out := api("f=quiet.shp&feat=d003_Y3__rises,a000_hp__max")
	if len(out) != 1 || out[0].Index != 3 || !out[0].Focus || out[0].Rises != 0 || out[0].On == nil || len(out[0].On) != 0 {
		t.Errorf("тихий цикл, фокус Y3: %+v", out)
	}
	// чужое имя (другой набор битов) не подсвечивается
	if out := api("f=quiet.shp&feat=d003_Z9__rises"); len(out) != 0 {
		t.Errorf("чужое имя: %+v", out)
	}
	out = api("f=busy.shp&feat=d005_Y5__rises")
	if len(out) != 7 || out[0].Index != 5 || !out[0].Focus || out[0].Rises != 10 || out[1].Focus || out[1].Index != 1 {
		t.Errorf("переключается: %+v", out[:min(3, len(out))])
	}
}
