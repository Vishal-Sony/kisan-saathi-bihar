package web

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"net/url"
	"slices"

	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/advisor"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static
var staticFS embed.FS

// page is the data every template receives.
type page struct {
	Title      string
	Profile    *Profile
	AgentPhone string
	Body       any
}

const chartRow = 44 // vertical space per bar in the SVG chart

var funcs = template.FuncMap{
	"levelText": func(l advisor.Level) string {
		switch l {
		case advisor.Good:
			return "Good deal"
		case advisor.Warn:
			return "Be careful"
		default:
			return "Warning"
		}
	},
	"hasValue":    func(v url.Values, key, want string) bool { return slices.Contains(v[key], want) },
	"chartHeight": func(c *advisor.Chart) int { return len(c.Bars) * chartRow },
	"barTextY":    func(i int) int { return i*chartRow + 14 },
	"barY":        func(i int) int { return i*chartRow + 20 },
	"barWidth":    func(pct int) float64 { return float64(pct) * 3.2 }, // viewBox is 320 wide
}

// loadTemplates parses the shared layout once per page so each page can define "content".
// forms holds one <name>.html per module in addition to the core pages.
func loadTemplates(forms fs.FS, names []string) (map[string]*template.Template, error) {
	base, err := template.New("").Funcs(funcs).ParseFS(templateFS, "templates/layout.html", "templates/icons.html")
	if err != nil {
		return nil, fmt.Errorf("parse layout: %w", err)
	}
	pages := map[string]*template.Template{}
	parse := func(fsys fs.FS, name, path string) error {
		t, err := template.Must(base.Clone()).ParseFS(fsys, path)
		if err != nil {
			return fmt.Errorf("parse page %s: %w", name, err)
		}
		pages[name] = t
		return nil
	}
	for _, name := range []string{"home", "profile", "result", "error", "callback"} {
		if err := parse(templateFS, name, "templates/"+name+".html"); err != nil {
			return nil, err
		}
	}
	for _, name := range names {
		if err := parse(forms, name, name+".html"); err != nil {
			return nil, err
		}
	}
	return pages, nil
}

// render executes a page into a buffer first so a template error never sends half a page.
func (s *Server) render(w http.ResponseWriter, r *http.Request, status int, name, title string, body any) {
	t, ok := s.pages[name]
	if !ok {
		s.log.Error("missing template", "name", name)
		http.Error(w, "Something went wrong.", http.StatusInternalServerError)
		return
	}
	var buf bytes.Buffer
	data := page{Title: title, Profile: s.profileFrom(r), AgentPhone: s.agentPhone, Body: body}
	if err := t.ExecuteTemplate(&buf, "layout", data); err != nil {
		s.log.Error("render template", "name", name, "err", err)
		http.Error(w, "Something went wrong.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// Pages can show the farmer's district and results; shared devices should not keep them.
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}

func (s *Server) renderError(w http.ResponseWriter, r *http.Request, status int, heading, msg, back string) {
	s.render(w, r, status, "error", heading, map[string]string{"Heading": heading, "Message": msg, "Back": back})
}
