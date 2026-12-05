package weather

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestForecastParsesAndCaches(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Query().Get("latitude") != "25.7800" {
			t.Errorf("latitude %q", r.URL.Query().Get("latitude"))
		}
		_, _ = w.Write([]byte(`{"current":{"temperature_2m":28.5,"relative_humidity_2m":82},"daily":{"precipitation_sum":[0,12.5,3]}}`))
	}))
	defer srv.Close()
	o := NewOpenMeteo()
	o.BaseURL = srv.URL
	for i := 0; i < 3; i++ {
		f, err := o.Forecast(context.Background(), 25.78, 87.47)
		if err != nil || f.HumidityPct != 82 || f.Rain3DaysMM != 15.5 || f.TempC != 28.5 {
			t.Fatalf("got %+v err %v", f, err)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("want 1 upstream call thanks to cache, got %d", calls.Load())
	}
}

func TestForecastErrors(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
	}{
		{"server_error", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) }},
		{"bad_json", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("{")) }},
		{"too_slow", func(w http.ResponseWriter, _ *http.Request) { time.Sleep(200 * time.Millisecond) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(tt.handler)
			defer srv.Close()
			o := NewOpenMeteo()
			o.BaseURL, o.Client.Timeout = srv.URL, 50*time.Millisecond
			if _, err := o.Forecast(context.Background(), 1, 1); err == nil {
				t.Fatal("want error")
			}
		})
	}
}

func TestConcurrentRequestsShareOneFetch(t *testing.T) {
	var calls atomic.Int32
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		<-release
		_, _ = w.Write([]byte(`{"current":{"relative_humidity_2m":70},"daily":{"precipitation_sum":[1]}}`))
	}))
	defer srv.Close()
	o := NewOpenMeteo()
	o.BaseURL = srv.URL
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if f, err := o.Forecast(context.Background(), 25.6, 85.1); err != nil || f.HumidityPct != 70 {
				t.Errorf("got %+v err %v", f, err)
			}
		}()
	}
	time.Sleep(50 * time.Millisecond) // let all five callers arrive while the first fetch is in flight
	close(release)
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("want 1 upstream call for 5 concurrent callers, got %d", calls.Load())
	}
}
