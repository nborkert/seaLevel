package web

// Security fuzz tests (docs/SECURITY_REVIEW.md): the query-string parser
// and the full HTML/fragment render path are fed arbitrary input.

import (
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"
)

func FuzzSecParseInputs(f *testing.F) {
	for _, s := range []string{
		"", "sal=60000&th=3900&d1=sl,30000,6.39,338.97",
		"d1=cc,1e308,NaN,Inf,%3Cscript%3E", "d9=cc,1,1,1&d10b=5", "sal=-0&k=%E2%88%925",
		"hz=999999999999&yrs=-1&age=200&tage=1&dly=99", "d1l=%00%1b%E2%80%AE&d1b=1",
		"d1=,,,,,,,,", "tgt=8&d8b=1", "sal=0x10&th=1_000&x=1e3", strings.Repeat("d1=", 600),
		"%zz&&==&a=%", "dx=1&tgt=1",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		q, _ := url.ParseQuery(raw) // best-effort, as net/http does
		in, _ := ParseInputs(q)
		if len(in.Debts) > MaxDebts {
			t.Fatalf("%d debts", len(in.Debts))
		}
		for _, d := range in.Debts {
			if utf8.RuneCountInString(d.Label) > maxLabelRunes || !utf8.ValidString(d.Label) {
				t.Fatalf("bad label %q", d.Label)
			}
			for _, r := range d.Label {
				if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
					t.Fatalf("control rune %U in label", r)
				}
			}
			for _, v := range []float64{d.Balance, d.APR, d.Min} {
				if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
					t.Fatalf("bad debt number %v", v)
				}
			}
		}
		for i := range numFields {
			fd := &numFields[i]
			v := *fd.ptr(in)
			if math.IsNaN(v) || math.IsInf(v, 0) || v < fd.Min || v > fd.Max {
				t.Fatalf("%s=%v outside [%v,%v]", fd.Key, v, fd.Min, fd.Max)
			}
		}
		// The canonical query must be stable and stay under the URL limit,
		// otherwise internal links would 414.
		cq := in.Query()
		if len(cq) > MaxQueryBytes*4 {
			t.Fatalf("canonical query too long: %d", len(cq))
		}
		q2, err := url.ParseQuery(cq)
		if err != nil {
			t.Fatalf("canonical query does not parse: %v", err)
		}
		// SEC-L5: cleanLabel can leave a trailing space after truncating to
		// 40 runes, so one extra round may still trim it; after that the
		// canonical form must be a fixed point.
		in2, _ := ParseInputs(q2)
		cq2 := in2.Query()
		q3, _ := url.ParseQuery(cq2)
		in3, _ := ParseInputs(q3)
		if got := in3.Query(); got != cq2 {
			t.Fatalf("canonical query not idempotent:\n%s\n%s", cq2, got)
		}
	})
}

var secPaths = []string{"/", "/debts", "/match", "/pay-or-invest", "/cost-of-waiting", "/emergency-fund", "/student-loans", "/baby", "/about"}

// FuzzSecRender sends a fuzzed debt nickname (prefixed with markers in
// element and attribute contexts) to every page, full and fragment, and
// checks that no marker survives unescaped.
func FuzzSecRender(f *testing.F) {
	for _, s := range []string{"", "</title><script>alert(1)</script>", `"><svg onload=alert(1)>`, "' x='", "]]>", "{{.}}", "\xff"} {
		f.Add(s, uint8(0))
	}
	s, err := New(Options{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }})
	if err != nil {
		f.Fatal(err)
	}
	h := s.Handler()
	f.Fuzz(func(t *testing.T, label string, pick uint8) {
		lbl := `<zq"zq'zq` + label
		v := url.Values{}
		v.Set("d1l", lbl)
		v.Set("d1b", "5000")
		v.Set("d1r", "20")
		v.Set("d1m", "50")
		v.Set("d2", "cc,1000,10,30,"+lbl)
		v.Set("sal", label) // reflected in the "couldn't read" message
		v.Set("tgt", "1")
		path := secPaths[int(pick)%len(secPaths)]
		req := httptest.NewRequest(http.MethodGet, path+"?"+v.Encode(), nil)
		if pick&0x80 != 0 {
			req.Header.Set("X-Fragment", "1")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code == http.StatusRequestURITooLong {
			return
		}
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d", path, rec.Code)
		}
		body := rec.Body.String()
		for _, m := range []string{"<zq", `"zq`, "'zq"} {
			if strings.Contains(body, m) {
				i := strings.Index(body, m)
				t.Fatalf("%s: unescaped marker %q at %q", path, m, body[max(0, i-60):min(len(body), i+60)])
			}
		}
		if strings.Contains(body, "<script>") {
			t.Fatalf("%s: inline script in output", path)
		}
	})
}
