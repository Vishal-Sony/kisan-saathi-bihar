package advisor

import (
	"errors"
	"net/url"
	"testing"
)

func TestRupees(t *testing.T) {
	for in, want := range map[float64]string{0: "₹0", 419: "₹419", 2369: "₹2,369", 123456: "₹1,23,456", 10000000: "₹1,00,00,000", -8380: "-₹8,380"} {
		if got := Rupees(in); got != want {
			t.Errorf("Rupees(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestNumber(t *testing.T) {
	tests := []struct {
		name, raw string
		optional  bool
		want      float64
		wantErr   bool
	}{
		{"valid", "1,950", false, 1950, false},
		{"empty_required", "", false, 0, true},
		{"empty_optional", "", true, 0, false},
		{"not_a_number", "abc", false, 0, true},
		{"below_min", "-5", false, 0, true},
		{"above_max", "999999", false, 0, true},
		{"nan", "NaN", false, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Number(url.Values{"x": {tt.raw}}, "x", "a value", 0, 10000, tt.optional)
			var ie *InputError
			if tt.wantErr != (err != nil) || (err != nil && !errors.As(err, &ie)) || got != tt.want {
				t.Fatalf("got %v err %v", got, err)
			}
		})
	}
}

func TestInputErrorMessage(t *testing.T) {
	if (&InputError{Field: "offer", Msg: "Please enter a price."}).Error() != "offer: Please enter a price." {
		t.Fatal("unexpected error text")
	}
}
