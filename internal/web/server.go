// Package web serves the Kisan Saathi web app: server-rendered pages that work
// on basic phones without JavaScript, enhanced by a small script when available.
package web

import (
	"errors"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/advisor"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/ai"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/history"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/store"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/weather"
)

const maxFormBytes = 64 << 10 // 64 KB is far more than any of our forms need

// FormDataProvider is implemented by advisors whose form needs reference data (e.g. product lists).
type FormDataProvider interface {
	FormData() any
}

// Server holds the web app's dependencies.
type Server struct {
	store      *store.Store
	advisors   map[string]advisor.Advisor
	metas      []advisor.Meta
	pages      map[string]*template.Template
	log        *slog.Logger
	agentPhone string
	now        func() time.Time
	routes     []Registrar
	caller     CallBacker // nil disables call-back
	callLimit  *limiter
	askLimit   *rateLimiter
	ai         ai.Client        // nil: chat answers with help text only
	history    history.Store    // nil disables history
	weather    weather.Provider // nil hides weather on the dashboard
}

// Options configures a Server.
type Options struct {
	Store      *store.Store
	Advisors   []advisor.Advisor
	Log        *slog.Logger
	AgentPhone string
	Now        func() time.Time // injectable clock for tests
	Forms      fs.FS            // module form templates; defaults to the embedded templates
	Routes     []Registrar      // extra route groups, e.g. the phone channel
	CallBacker CallBacker       // places free calls to farmers; nil disables the feature
	AI         ai.Client        // answers chat questions from our data; nil disables AI answers
	History    history.Store    // stores past checks; nil disables history
	Weather    weather.Provider // dashboard weather; nil hides it
}

// callWindow is the minimum gap between call-backs to the same number or from the same visitor.
const callWindow = 2 * time.Minute

// asksPerMinute caps module submissions per visitor, protecting the AI quota from abuse.
const asksPerMinute = 20

// Registrar adds its own routes to the server's mux.
type Registrar interface {
	Register(mux *http.ServeMux)
}

// NewServer parses templates once and indexes the advisors.
func NewServer(o Options) (*Server, error) {
	s := &Server{store: o.Store, advisors: map[string]advisor.Advisor{}, log: o.Log, agentPhone: o.AgentPhone, now: o.Now, routes: o.Routes, caller: o.CallBacker,
		history: o.History, weather: o.Weather, ai: o.AI}
	if s.now == nil {
		s.now = time.Now
	}
	s.callLimit = newLimiter(callWindow, s.now)
	s.askLimit = newRateLimiter(asksPerMinute, time.Minute, s.now)
	names := make([]string, 0, len(o.Advisors))
	for _, a := range o.Advisors {
		m := a.Meta()
		s.advisors[m.Name] = a
		s.metas = append(s.metas, m)
		names = append(names, m.Name)
	}
	forms := o.Forms
	if forms == nil {
		forms, _ = fs.Sub(templateFS, "templates") // embedded at build time, so Sub cannot fail
	}
	pages, err := loadTemplates(forms, names)
	if err != nil {
		return nil, err
	}
	s.pages = pages
	return s, nil
}

// Handler returns the full HTTP handler with middleware applied.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.handleChatPage)
	mux.HandleFunc("POST /chat", s.handleChat)
	mux.HandleFunc("GET /dashboard", s.handleHome)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	mux.HandleFunc("GET /sw.js", s.handleServiceWorker)
	mux.HandleFunc("GET /offline-rules.json", s.handleOfflineRules)
	mux.HandleFunc("GET /profile", s.handleProfileForm)
	mux.HandleFunc("POST /profile", s.handleProfileSave)
	mux.HandleFunc("GET /history", s.handleHistory)
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/static/favicon.svg", http.StatusMovedPermanently)
	})
	mux.HandleFunc("GET /callback", s.handleCallbackForm)
	mux.HandleFunc("POST /callback", s.handleCallbackSubmit)
	static, _ := fs.Sub(staticFS, "static") // static is embedded at build time, so Sub cannot fail
	mux.Handle("GET /static/", cacheFor(24*time.Hour, http.StripPrefix("/static/", http.FileServerFS(static))))
	for name := range s.advisors {
		mux.HandleFunc("GET /"+name, s.handleModuleForm)
		mux.HandleFunc("POST /"+name, s.handleModuleSubmit)
	}
	for _, r := range s.routes {
		r.Register(mux)
	}
	return s.recoverer(securityHeaders(limitBody(mux)))
}

type tile struct {
	advisor.Meta
	StageClass string
}

func (s *Server) tiles() []tile {
	tiles := make([]tile, 0, len(s.metas))
	for _, m := range s.metas {
		tiles = append(tiles, tile{Meta: m, StageClass: strings.ToLower(m.Stage)})
	}
	return tiles
}

// module maps the request path ("/sell") to a registered advisor.
func (s *Server) module(r *http.Request) (advisor.Advisor, string) {
	name := strings.TrimPrefix(r.URL.Path, "/")
	return s.advisors[name], name
}

func (s *Server) formBody(a advisor.Advisor, values url.Values, errMsg string) map[string]any {
	body := map[string]any{"Meta": a.Meta(), "Values": values, "Error": errMsg}
	if p, ok := a.(FormDataProvider); ok {
		body["Data"] = p.FormData()
	}
	return body
}

func (s *Server) handleModuleForm(w http.ResponseWriter, r *http.Request) {
	a, name := s.module(r)
	if s.profileFrom(r) == nil {
		http.Redirect(w, r, "/profile?next=/"+name, http.StatusSeeOther)
		return
	}
	s.render(w, r, http.StatusOK, name, a.Meta().Title, s.formBody(a, url.Values{}, ""))
}

func (s *Server) handleModuleSubmit(w http.ResponseWriter, r *http.Request) {
	a, name := s.module(r)
	p := s.profileFrom(r)
	if p == nil {
		http.Redirect(w, r, "/profile?next=/"+name, http.StatusSeeOther)
		return
	}
	if !s.askLimit.allow(clientIP(r)) {
		s.renderError(w, r, http.StatusTooManyRequests, "Too many checks", "Please wait a minute and try again, or talk to a person.", "/"+name)
		return
	}
	if err := r.ParseForm(); err != nil {
		s.renderError(w, r, http.StatusBadRequest, "Could not read the form", "Please try again.", "/"+name)
		return
	}
	v, err := a.Handle(r.Context(), s.context(p), r.PostForm)
	var inErr *advisor.InputError
	switch {
	case errors.As(err, &inErr):
		s.render(w, r, http.StatusBadRequest, name, a.Meta().Title, s.formBody(a, r.PostForm, inErr.Msg))
	case err != nil:
		s.log.Error("advisor failed", "module", name, "err", err)
		s.renderError(w, r, http.StatusInternalServerError, "Something went wrong", "We could not check this right now. Please try again or talk to a person.", "/"+name)
	default:
		s.record(w, r, v)
		s.render(w, r, http.StatusOK, "result", v.Headline, v)
	}
}
