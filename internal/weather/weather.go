// Package weather fetches a short forecast from Open-Meteo (free, no API key)
// and caches it per location, so pest advice can account for humidity and rain.
package weather

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"
)

// Forecast is the weather that matters for pest and spray decisions.
type Forecast struct {
	TempC       float64
	HumidityPct float64
	Rain3DaysMM float64 // total rain expected today and the next two days
}

// Provider returns a forecast for a location. It must be safe for concurrent use.
type Provider interface {
	Forecast(ctx context.Context, lat, lon float64) (Forecast, error)
}

// OpenMeteo calls the Open-Meteo API and caches results for TTL.
type OpenMeteo struct {
	BaseURL string
	Client  *http.Client
	TTL     time.Duration

	mu    sync.Mutex
	cache map[string]cached
}

type cached struct {
	f   Forecast
	exp time.Time
}

// NewOpenMeteo returns a provider with a short timeout and a one-hour cache.
func NewOpenMeteo() *OpenMeteo {
	return &OpenMeteo{
		BaseURL: "https://api.open-meteo.com/v1/forecast",
		Client:  &http.Client{Timeout: 3 * time.Second},
		TTL:     time.Hour,
		cache:   map[string]cached{},
	}
}

type apiResponse struct {
	Current struct {
		Temp     float64 `json:"temperature_2m"`
		Humidity float64 `json:"relative_humidity_2m"`
	} `json:"current"`
	Daily struct {
		Rain []float64 `json:"precipitation_sum"`
	} `json:"daily"`
}

// Forecast returns cached weather if fresh, otherwise fetches it.
func (o *OpenMeteo) Forecast(ctx context.Context, lat, lon float64) (Forecast, error) {
	key := strconv.FormatFloat(lat, 'f', 2, 64) + "," + strconv.FormatFloat(lon, 'f', 2, 64)
	o.mu.Lock()
	if c, ok := o.cache[key]; ok && time.Now().Before(c.exp) {
		o.mu.Unlock()
		return c.f, nil
	}
	o.mu.Unlock()

	q := url.Values{
		"latitude": {strconv.FormatFloat(lat, 'f', 4, 64)}, "longitude": {strconv.FormatFloat(lon, 'f', 4, 64)},
		"current": {"temperature_2m,relative_humidity_2m"}, "daily": {"precipitation_sum"},
		"forecast_days": {"3"}, "timezone": {"Asia/Kolkata"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, o.BaseURL+"?"+q.Encode(), nil)
	if err != nil {
		return Forecast{}, fmt.Errorf("build weather request: %w", err)
	}
	resp, err := o.Client.Do(req)
	if err != nil {
		return Forecast{}, fmt.Errorf("fetch weather: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Forecast{}, fmt.Errorf("fetch weather: status %d", resp.StatusCode)
	}
	var r apiResponse
	if err := json.NewDecoder(http.MaxBytesReader(nil, resp.Body, 64<<10)).Decode(&r); err != nil {
		return Forecast{}, fmt.Errorf("decode weather: %w", err)
	}
	f := Forecast{TempC: r.Current.Temp, HumidityPct: r.Current.Humidity}
	for _, mm := range r.Daily.Rain {
		f.Rain3DaysMM += mm
	}
	o.mu.Lock()
	o.cache[key] = cached{f: f, exp: time.Now().Add(o.TTL)}
	o.mu.Unlock()
	return f, nil
}
