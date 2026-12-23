package cgroups_lag_page

import (
	"fmt"
	"image/color"
	"math"
	"strconv"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/NimbleMarkets/ntcharts/v2/linechart/timeserieslinechart"
)

const (
	minChartWidth  = 20
	minChartHeight = 6
)

// chartPoint is a value of a line at a moment, a gap breaks the line.
type chartPoint struct {
	At    time.Time
	Value float64
	Gap   bool
}

type chartSeries struct {
	Name   string
	Color  color.Color
	Points []chartPoint
}

// buildChart draws the series as braille lines over time in width by height cells.
// It is the only place that knows the chart library, so it can be swapped.
func buildChart(width, height int, series []chartSeries) string {
	if width < minChartWidth || height < minChartHeight {
		return "window too small for chart"
	}

	var from, to time.Time
	maxValue := 0.0
	for _, s := range series {
		for _, p := range s.Points {
			if from.IsZero() || p.At.Before(from) {
				from = p.At
			}
			if p.At.After(to) {
				to = p.At
			}
			if !p.Gap {
				maxValue = max(maxValue, p.Value)
			}
		}
	}
	if !to.After(from) {
		to = from.Add(time.Second)
	}

	chart := timeserieslinechart.New(width, height,
		timeserieslinechart.WithTimeRange(from, to),
		timeserieslinechart.WithYRange(0, math.Max(maxValue*1.1, 1)),
		timeserieslinechart.WithXLabelFormatter(func(_ int, v float64) string {
			return time.UnixMilli(int64(math.Round(v * 1e3))).Format("15:04:05")
		}),
		timeserieslinechart.WithYLabelFormatter(func(_ int, v float64) string {
			return compact(v)
		}),
		// a time label is 8 cells wide
		timeserieslinechart.WithXYSteps(10, 2),
	)

	// each run of points between gaps is a data set of its own, so no line is drawn across a gap
	var names []string
	for i, s := range series {
		style := lipgloss.NewStyle().Foreground(s.Color)
		segment := 0
		inSegment := false
		for _, p := range s.Points {
			if p.Gap {
				if inSegment {
					segment++
				}
				inSegment = false
				continue
			}
			name := fmt.Sprintf("%02d-%s-%d", i, s.Name, segment)
			if !inSegment {
				chart.SetDataSetStyle(name, style)
				names = append(names, name)
				inSegment = true
			}
			chart.PushDataSet(name, timeserieslinechart.TimePoint{Time: p.At, Value: p.Value})
		}
	}
	if len(names) == 0 {
		chart.DrawXYAxisAndLabel()
		return chart.View()
	}
	chart.DrawBrailleDataSets(names)
	return chart.View()
}

// compact formats a number in a few characters, e.g. 950, 12.3k or 4.1M.
func compact(v float64) string {
	abs := math.Abs(v)
	switch {
	case abs >= 1e9:
		return trimZero(v/1e9) + "G"
	case abs >= 1e6:
		return trimZero(v/1e6) + "M"
	case abs >= 1e3:
		return trimZero(v/1e3) + "k"
	default:
		return strconv.FormatFloat(math.Round(v), 'f', -1, 64)
	}
}

func trimZero(v float64) string {
	s := strconv.FormatFloat(v, 'f', 1, 64)
	if len(s) > 2 && s[len(s)-2:] == ".0" {
		return s[:len(s)-2]
	}
	return s
}
