package voice

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCallBackSendsTwilioRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, _ := r.BasicAuth()
		_ = r.ParseForm()
		if r.URL.Path != "/2010-04-01/Accounts/AC1/Calls.json" || user != "AC1" || pass != "tok" ||
			r.PostForm.Get("To") != "+919876543210" || r.PostForm.Get("Url") != "https://example.test/voice/incoming" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()
	c := NewTwilioCaller("AC1", "tok", "+15550000000", "https://example.test/voice/incoming")
	c.BaseURL = srv.URL
	if err := c.CallBack(context.Background(), "+919876543210"); err != nil {
		t.Fatal(err)
	}
	c.AuthToken = "wrong"
	if err := c.CallBack(context.Background(), "+919876543210"); err == nil {
		t.Fatal("want error on non-201")
	}
}
