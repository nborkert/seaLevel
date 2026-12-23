package web

// Security fuzz test for M8 (docs/SECURITY_REVIEW.md §6): every M8 param,
// plus the M1/M7 inputs it reads, gets arbitrary text, duplicated values and
// hostile numbers. /baby must render (full and fragment) without panics,
// within a time bound, with nothing reflected unescaped, a generic <title>,
// the share warning, and no query data in the logs.

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

var babyFuzzKeys = []string{"bby", "chc", "bco", "bhp", "bot", "lvw", "lvp", "shr", "bfs", "dcf", "fs", "agi", "th", "rent", "ess", "sal", "dep"}

var reTitle = regexp.MustCompile(`(?s)<title>(.*?)</title>`)

func FuzzSecBabyParams(f *testing.F) {
	for _, s := range []string{
		"", "0", "120", "121", "-1", "1e308", "NaN", "Inf", "-0", "0x7f", "1_000", "99999999999999999999",
		"<zq", `"><svg onload=alert(1)>`, "j", "s", "1", "on", "\xff", "%00", "1,2", "$10,000.50", "−5",
	} {
		f.Add(s, s, uint8(0), uint8(0))
	}
	buf := &syncBuf{}
	var mu sync.Mutex // fuzz workers are separate processes; this guards the reset below
	s, err := New(Options{Logger: slog.New(slog.NewJSONHandler(buf, nil)), Now: fixedNow})
	if err != nil {
		f.Fatal(err)
	}
	h := s.Handler()
	f.Fuzz(func(t *testing.T, a, b string, mask, pick uint8) {
		v := url.Values{}
		for i, k := range babyFuzzKeys {
			switch {
			case int(mask)>>(i%8)&1 == 1:
				v.Add(k, a)
			case i%3 == int(pick)%3:
				v.Add(k, b)
			}
			if pick&0x40 != 0 { // duplicated params: the first one wins
				v.Add(k, b)
			}
		}
		// A student loan with a hostile nickname reaches the RAP notice and
		// the timing insight's "Paying off your X" text.
		v.Set("d1", "sl,30000,6.39,50,<zq"+a)
		v.Set("d2", "car,9000,7,1000,"+b)
		in, _ := ParseInputs(v)
		for _, k := range []string{"bby", "chc", "bco", "bhp", "bot", "lvw", "lvp", "shr", "bfs"} {
			fd := fieldByKey[k]
			if x := *fd.ptr(in); x < fd.Min || x > fd.Max || x != x {
				t.Fatalf("%s=%v outside [%v,%v]", k, x, fd.Min, fd.Max)
			}
		}
		mu.Lock()
		defer mu.Unlock()
		buf.mu.Lock()
		buf.b.Reset()
		buf.mu.Unlock()
		req := httptest.NewRequest(http.MethodGet, "/baby?"+v.Encode(), nil)
		frag := pick&0x80 != 0
		if frag {
			req.Header.Set("X-Fragment", "1")
		}
		rec := httptest.NewRecorder()
		start := time.Now()
		h.ServeHTTP(rec, req)
		if d := time.Since(start); d > 2*time.Second {
			t.Fatalf("/baby took %v", d)
		}
		if rec.Code == http.StatusRequestURITooLong {
			return
		}
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d", rec.Code)
		}
		body := rec.Body.String()
		for _, m := range []string{"<zq", `"zq`, "'zq", "<svg onload", "<script>"} {
			if i := strings.Index(body, m); i >= 0 {
				t.Fatalf("unescaped %q at %q", m, body[max(0, i-60):min(len(body), i+60)])
			}
		}
		if !frag {
			ts := reTitle.FindStringSubmatch(body)
			if ts == nil || strings.ContainsAny(ts[1], "$0123456789") || strings.Contains(ts[1], "zq") {
				t.Fatalf("page <title> is not generic: %q", ts)
			}
			if !strings.Contains(body, "This link shows that you&#39;re planning for a baby.") &&
				!strings.Contains(body, "This link shows that you're planning for a baby.") {
				t.Fatal("share warning missing")
			}
		}
		if l := buf.String(); strings.Contains(l, "bby") || strings.Contains(l, "?") || strings.Contains(l, "zq") {
			t.Fatalf("query data in logs: %.300s", l)
		}
	})
}
