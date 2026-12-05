package advisor

import (
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
)

// Rupees formats an amount the Indian way: ₹1,23,456.
func Rupees(v float64) string {
	n := int64(math.Round(math.Abs(v)))
	s := strconv.FormatInt(n, 10)
	if len(s) > 3 {
		head, tail := s[:len(s)-3], s[len(s)-3:]
		var parts []string
		for len(head) > 2 {
			parts = append([]string{head[len(head)-2:]}, parts...)
			head = head[:len(head)-2]
		}
		parts = append([]string{head}, parts...)
		s = strings.Join(parts, ",") + "," + tail
	}
	if v < 0 {
		return "-₹" + s
	}
	return "₹" + s
}

// Number parses a numeric form field within [min, max]. Empty is allowed only when optional.
func Number(form url.Values, field, label string, min, max float64, optional bool) (float64, error) {
	raw := strings.TrimSpace(strings.ReplaceAll(form.Get(field), ",", ""))
	if raw == "" {
		if optional {
			return 0, nil
		}
		return 0, &InputError{Field: field, Msg: fmt.Sprintf("Please enter %s.", label)}
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(v) || v < min || v > max {
		return 0, &InputError{Field: field, Msg: fmt.Sprintf("Please enter %s between %g and %g.", label, min, max)}
	}
	return v, nil
}
