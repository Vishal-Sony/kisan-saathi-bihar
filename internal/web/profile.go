package web

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/advisor"
)

const profileCookie = "ks_profile"

// Profile is the farmer's saved context. It lives in a cookie, not on the server.
type Profile struct {
	District string
	Zone     string
	Crop     string
	CropName string
	Acres    float64
}

// parseProfile validates raw values against the reference data.
func (s *Server) parseProfile(v url.Values) (Profile, string) {
	d, ok := s.store.District(strings.TrimSpace(v.Get("district")))
	if !ok {
		return Profile{}, "Please choose your district."
	}
	c, ok := s.store.Crop(v.Get("crop"))
	if !ok {
		return Profile{}, "Please choose your crop."
	}
	acres, err := strconv.ParseFloat(v.Get("acres"), 64)
	if err != nil || acres < 0.1 || acres > 100 {
		return Profile{}, "Please enter land between 0.1 and 100 acres."
	}
	return Profile{District: d.Name, Zone: d.Zone, Crop: c.ID, CropName: c.Name, Acres: acres}, ""
}

// profileFrom reads and re-validates the cookie; a tampered cookie is ignored.
func (s *Server) profileFrom(r *http.Request) *Profile {
	ck, err := r.Cookie(profileCookie)
	if err != nil {
		return nil
	}
	v, err := url.ParseQuery(ck.Value)
	if err != nil {
		return nil
	}
	p, msg := s.parseProfile(v)
	if msg != "" {
		return nil
	}
	return &p
}

func (s *Server) context(p *Profile) advisor.FarmerContext {
	return advisor.FarmerContext{
		District: p.District, Zone: advisor.Zone(p.Zone), Crop: p.Crop,
		Acres: p.Acres, Month: s.now().Month(),
	}
}

func (s *Server) handleProfileForm(w http.ResponseWriter, r *http.Request) {
	body := map[string]any{"Districts": s.store.Districts(), "Crops": s.store.Crops(), "Next": safeNext(r.URL.Query().Get("next"))}
	if p := s.profileFrom(r); p != nil {
		body["District"], body["Crop"], body["Acres"] = p.District, p.Crop, p.Acres
	}
	s.render(w, r, http.StatusOK, "profile", "About your farm", body)
}

func (s *Server) handleProfileSave(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.renderError(w, r, http.StatusBadRequest, "Could not read the form", "Please try again.", "/profile")
		return
	}
	p, msg := s.parseProfile(r.PostForm)
	next := safeNext(r.PostForm.Get("next"))
	if msg != "" {
		body := map[string]any{"Districts": s.store.Districts(), "Crops": s.store.Crops(), "Next": next, "Error": msg,
			"District": r.PostForm.Get("district"), "Crop": r.PostForm.Get("crop"), "Acres": r.PostForm.Get("acres")}
		s.render(w, r, http.StatusBadRequest, "profile", "About your farm", body)
		return
	}
	val := url.Values{"district": {p.District}, "crop": {p.Crop}, "acres": {strconv.FormatFloat(p.Acres, 'f', -1, 64)}}
	http.SetCookie(w, &http.Cookie{
		Name: profileCookie, Value: val.Encode(), Path: "/", MaxAge: int((365 * 24 * time.Hour).Seconds()),
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: isHTTPS(r),
	})
	http.Redirect(w, r, next, http.StatusSeeOther)
}

// safeNext only allows local paths, preventing open redirects.
func safeNext(next string) string {
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.Contains(next, "\\") {
		return "/"
	}
	return next
}

func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}
