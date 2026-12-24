// Package web is the HTTP layer of the financial calculator: routing,
// security middleware, query-string parsing and validation, templates and
// static assets. All calculator state lives in the URL query string; the
// server stores nothing.
package web

import (
	"bytes"
	"embed"
	"hash/fnv"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/nborkert/seaLevel/internal/chart"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static
var staticFS embed.FS

// scripts are the page scripts covered by the ?v= version. A script missing
// here could stay in browser caches for up to a year after it changes.
var scripts = []string{"app.js", "nav.js", "scene.js", "sound.js", "tide.js", "world.js"}

// Server holds parsed templates and static assets. It is safe for
// concurrent use.
type Server struct {
	log     *slog.Logger
	now     func() time.Time
	pages   map[string]*template.Template
	css     []byte
	version string
	static  fs.FS
}

// Options configures a Server.
type Options struct {
	Logger *slog.Logger
	// Now returns the current time; it anchors "Mon YYYY" dates.
	// Defaults to time.Now.
	Now func() time.Time
}

// New parses templates and returns a ready Server.
func New(opt Options) (*Server, error) {
	s := &Server{log: opt.Logger, now: opt.Now}
	if s.log == nil {
		s.log = slog.Default()
	}
	if s.now == nil {
		s.now = time.Now
	}
	sub, err := fs.Sub(staticFS, "static")
	if err != nil {
		return nil, err
	}
	s.static = sub
	site, err := fs.ReadFile(sub, "style.css")
	if err != nil {
		return nil, err
	}
	s.css = append([]byte(chart.CSS+"\n"), site...)
	if s.version, err = assetVersion(sub, s.css); err != nil {
		return nil, err
	}

	base, err := template.New("base").Funcs(funcs).ParseFS(templateFS, "templates/layout.html", "templates/partials.html")
	if err != nil {
		return nil, err
	}
	s.pages = map[string]*template.Template{}
	for _, name := range []string{"module", "about", "notfound"} {
		t, err := template.Must(base.Clone()).ParseFS(templateFS, "templates/"+name+".html")
		if err != nil {
			return nil, err
		}
		s.pages[name] = t
	}
	return s, nil
}

// assetVersion hashes the styles and every page script into the ?v= value.
func assetVersion(static fs.FS, css []byte) (string, error) {
	h := fnv.New64a()
	h.Write(css)
	for _, name := range scripts {
		js, err := fs.ReadFile(static, name)
		if err != nil {
			return "", err
		}
		h.Write(js)
	}
	return strconv.FormatUint(h.Sum64(), 36), nil
}

var funcs = template.FuncMap{
	"money":    fmtMoney,
	"cents":    fmtMoneyCents,
	"pct":      fmtPct,
	"duration": fmtDuration,
	"href": func(path, q string) string {
		if q == "" {
			return path
		}
		return path + "?" + q
	},
	"hasRows": func(t chart.Table) bool { return len(t.Rows) > 0 },
}

// Handler returns the full middleware-wrapped handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	for _, m := range modules {
		pattern := "GET " + m.Path
		if m.Path == "/" {
			pattern = "GET /{$}"
		}
		mux.HandleFunc(pattern, s.moduleHandler(m))
	}
	mux.HandleFunc("GET /about", s.aboutHandler)
	// /health is the deploy check (Cloud Run reserves some paths ending in
	// "z", including /healthz, at its front end); /healthz stays for local use.
	health := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte("ok\n"))
	}
	mux.HandleFunc("GET /health", health)
	mux.HandleFunc("GET /healthz", health)
	mux.HandleFunc("GET /static/app.css", s.cssHandler)
	mux.Handle("GET /static/", s.staticHandler())
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/static/favicon.svg", http.StatusMovedPermanently)
	})
	mux.HandleFunc("/", s.notFoundHandler)

	var h http.Handler = mux
	h = limits(h)
	h = securityHeaders(h)
	h = compress(h)
	h = logRequests(s.log, h)
	h = recoverPanics(s.log, h)
	return h
}

// NavItem is one module tab.
type NavItem struct {
	Num     int
	Label   string
	Href    string
	Current bool
}

// Page is the data passed to every template.
type Page struct {
	Title       string
	Description string
	Module      *Module
	Nav         []NavItem
	Form        *Form
	R           *Results
	Query       string
	Adjustments []Adjustment
	Version     string
	Year        int
	// Modules is the number of calculators (for "Calculator N of M").
	Modules   int
	AboutHref string
	HomeHref  string
	// ShareNote warns what the share link reveals. ShareRemoveHref is this
	// page's link without the baby details, shown when ShareHasBaby; app.js
	// keeps both in sync as the inputs change (ShareStrip lists the keys).
	ShareNote       string
	ShareRemoveHref string
	ShareHasBaby    bool
	ShareStrip      string
}

const babyShareNote = "This link shows that you're planning for a baby."

func (s *Server) newPage(title string, cur *Module, in *Inputs) *Page {
	q := in.Query()
	p := &Page{Title: title, Module: cur, Query: q, Version: s.version, Year: s.now().Year(), Modules: len(modules),
		Adjustments: in.Adjustments, AboutHref: hrefQ("/about", q), HomeHref: hrefQ("/", q)}
	for _, m := range modules {
		p.Nav = append(p.Nav, NavItem{Num: m.Num, Label: m.Short, Href: hrefQ(m.Path, q), Current: m == cur})
	}
	if cur != nil && cur.ShareNote != "" {
		p.ShareNote = cur.ShareNote
	}
	// SEC-M3: the baby keys ride in every page's links, so warn on any page.
	if p.ShareHasBaby = in.HasBabyPlan(); p.ShareHasBaby {
		p.ShareNote = babyShareNote
	}
	if p.ShareNote != "" && cur != nil {
		p.ShareRemoveHref = hrefQ(cur.Path, in.QueryWithoutBaby())
		p.ShareStrip = strings.Join(babyKeys, " ")
	}
	return p
}

func hrefQ(path, q string) string {
	if q == "" {
		return path
	}
	return path + "?" + q
}

func (s *Server) moduleHandler(m *Module) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		in, _ := ParseQuery(r.URL.RawQuery)
		p := s.newPage(m.Title, m, in)
		p.Description = m.Question
		p.Form = s.buildForm(m, in)
		if m.build != nil {
			p.R = m.build(s, in)
		} else {
			p.R = placeholderResults(m)
		}
		if p.R.Next == nil {
			p.R.Next = nextLink(m, p.Query)
		}
		switch r.Header.Get("X-Fragment") {
		case "1": // results only
			w.Header().Add("Vary", "X-Fragment")
			s.render(w, r, "module", "results", http.StatusOK, p)
			return
		case "all": // form + results, so field errors refresh too (app.js)
			w.Header().Add("Vary", "X-Fragment")
			s.render(w, r, "module", "live", http.StatusOK, p)
			return
		}
		w.Header().Add("Vary", "X-Fragment")
		s.render(w, r, "module", "layout", http.StatusOK, p)
	}
}

func nextLink(m *Module, q string) *Link {
	for i, mm := range modules {
		if mm == m && i+1 < len(modules) {
			n := modules[i+1]
			return &Link{Label: "Next: " + n.Short, Sub: n.Question, Href: hrefQ(n.Path, q)}
		}
	}
	return &Link{Label: "Back to your snapshot", Sub: "See your whole picture and your next step.", Href: hrefQ("/", q)}
}

func placeholderResults(m *Module) *Results {
	return &Results{
		Headline: Insight{Pre: "This calculator is ", Strong: "almost ready", Post: "."},
		Tone:     "info",
	}
}

func (s *Server) aboutHandler(w http.ResponseWriter, r *http.Request) {
	in, _ := ParseInputs(r.URL.Query())
	p := s.newPage("About our numbers", nil, in)
	p.Description = "Where our default numbers come from, and how we calculate."
	p.R = &Results{Sources: sources}
	s.render(w, r, "about", "layout", http.StatusOK, p)
}

func (s *Server) notFoundHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	p := s.newPage("Page not found", nil, DefaultInputs())
	s.render(w, r, "notfound", "layout", http.StatusNotFound, p)
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, page, name string, status int, p *Page) {
	var buf bytes.Buffer
	if err := s.pages[page].ExecuteTemplate(&buf, name, p); err != nil {
		s.log.Error("template error", slog.String("path", r.URL.Path), slog.String("template", page+"/"+name), slog.String("err", err.Error()))
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Something went wrong on our side. Please try again.\n"))
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// Pages contain the user's numbers: never cache them.
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(buf.Bytes())
	}
}

func (s *Server) cssHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	s.cacheHeaders(w, r)
	_, _ = w.Write(s.css)
}

func (s *Server) cacheHeaders(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("v") == s.version {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=300")
	}
}

func (s *Server) staticHandler() http.Handler {
	fsrv := http.StripPrefix("/static/", http.FileServerFS(s.static))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// No directory listings, no dotfiles.
		if strings.HasSuffix(r.URL.Path, "/") || strings.Contains(r.URL.Path, "/.") {
			s.notFoundHandler(w, r)
			return
		}
		s.cacheHeaders(w, r)
		fsrv.ServeHTTP(w, r)
	})
}
