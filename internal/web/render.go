package web

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"net/http"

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
	"chartHeight": func(c *advisor.Chart) int { return len(c.Bars) * chartRow },
	"barTextY":    func(i int) int { return i*chartRow + 14 },
	"barY":        func(i int) int { return i*chartRow + 20 },
	"barWidth":    func(pct int) float64 { return float64(pct) * 3.2 }, // viewBox is 320 wide
}

// loadTemplates parses the shared layout once per page so each page can define "content".
// names lists module form templates (templates/<name>.html) in addition to the core pages.
func loadTemplates(names []string) (map[string]*template.Template, error) {
	base, err := template.New("").Funcs(funcs).ParseFS(templateFS, "templates/layout.html", "templates/icons.html")
	if err != nil {
		return nil, fmt.Errorf("parse layout: %w", err)
	}
	pages := map[string]*template.Template{}
	for _, name := range append([]string{"home", "profile", "result", "error"}, names...) {
		t, err := template.Must(base.Clone()).ParseFS(templateFS, "templates/"+name+".html")
		if err != nil {
			return nil, fmt.Errorf("parse page %s: %w", name, err)
		}
		pages[name] = t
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
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}

func (s *Server) renderError(w http.ResponseWriter, r *http.Request, status int, heading, msg, back string) {
	s.render(w, r, status, "error", heading, map[string]string{"Heading": heading, "Message": msg, "Back": back})
}
