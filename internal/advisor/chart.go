package advisor

// Bar is one bar of a comparison chart.
type Bar struct {
	Label     string
	Display   string // formatted value, e.g. "₹2,369"
	Value     float64
	Width     int  // percent of the widest bar, filled by NewChart
	Highlight bool // marks the farmer's own number
}

// Chart is a simple horizontal bar chart rendered as inline SVG.
type Chart struct {
	Title string
	Bars  []Bar
}

// NewChart scales bar widths relative to the largest value.
func NewChart(title string, bars ...Bar) *Chart {
	max := 0.0
	for _, b := range bars {
		if b.Value > max {
			max = b.Value
		}
	}
	for i := range bars {
		if max > 0 && bars[i].Value > 0 {
			bars[i].Width = int(bars[i].Value / max * 100)
			if bars[i].Width < 2 {
				bars[i].Width = 2
			}
		}
	}
	return &Chart{Title: title, Bars: bars}
}
