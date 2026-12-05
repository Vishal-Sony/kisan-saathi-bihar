package voice

import (
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/url"
	"sort"
	"strings"
)

// validSignature checks Twilio's X-Twilio-Signature: base64(HMAC-SHA1(token, url + sorted key/value pairs)).
// publicURL must be the exact external URL Twilio called, since the app runs behind a proxy.
func validSignature(token, fullURL string, form url.Values, signature string) bool {
	if token == "" || signature == "" {
		return false
	}
	keys := make([]string, 0, len(form))
	for k := range form {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString(fullURL)
	for _, k := range keys {
		for _, v := range form[k] {
			b.WriteString(k)
			b.WriteString(v)
		}
	}
	mac := hmac.New(sha1.New, []byte(token))
	mac.Write([]byte(b.String()))
	expected := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(signature))
}

// callKey derives a secret from the auth token. We put it in every webhook URL we give
// Twilio, so calls are verified even when the signature header does not arrive
// (observed on Render with a trial account).
func callKey(token string) string {
	if token == "" {
		return ""
	}
	mac := hmac.New(sha256.New, []byte(token))
	mac.Write([]byte("kisan-saathi-voice-webhook"))
	return hex.EncodeToString(mac.Sum(nil))[:32]
}

// withKey turns a webhook path into the absolute URL Twilio should call, including the call key.
func (h *Handler) withKey(path string) string {
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	return h.publicURL + path + sep + "k=" + h.key
}

// fromTwilio verifies the request. A signature, when present, must be valid: the
// key can never override a bad signature. Only when no signature arrives at all
// (seen behind Render's proxy) is the secret call key accepted, if enabled.
func (h *Handler) fromTwilio(r *http.Request) bool {
	if sig := r.Header.Get("X-Twilio-Signature"); sig != "" {
		return validSignature(h.authToken, h.publicURL+r.URL.RequestURI(), r.PostForm, sig)
	}
	k := r.URL.Query().Get("k")
	return h.keyFallback && h.key != "" && k != "" && hmac.Equal([]byte(k), []byte(h.key))
}

// requireTwilio rejects any request that did not come from Twilio.
func (h *Handler) requireTwilio(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		h.log.Info("voice request", "path", r.URL.Path, "module", r.URL.Query().Get("m"),
			"has_signature", r.Header.Get("X-Twilio-Signature") != "", "has_key", r.URL.Query().Get("k") != "",
			"call_status", r.PostForm.Get("CallStatus")) // never log what the farmer said
		if !h.fromTwilio(r) {
			h.log.Warn("rejected voice request: bad or missing Twilio signature",
				"checked_url", h.publicURL+r.URL.Path, "has_signature", r.Header.Get("X-Twilio-Signature") != "",
				"token_set", h.authToken != "")
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next(w, r)
	}
}
