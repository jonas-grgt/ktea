// Package banner draws a message above a page that stays until the page removes it, such as how a change ended.
package banner

import (
	"image/color"

	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/ui/components/cmdbar"
)

type Level int

const (
	// Progress is for what is still going on
	Progress Level = iota
	Success
	Warning
	Failure
)

// Render draws text in the color of level, over the width of the window.
func Render(level Level, text string, width int) string {
	c := level.color()
	return styles.CmdBarWithWidth(width - cmdbar.BorderedPadding).
		BorderForeground(c).
		Render(styles.FG(c).Bold(true).Render(text))
}

// Mark starts an outcome, so that it does not depend on its color.
func (l Level) Mark() string {
	switch l {
	case Success:
		return "✔ "
	case Failure:
		return "✘ "
	case Warning:
		return "! "
	default:
		return "… "
	}
}

func (l Level) color() color.Color {
	switch l {
	case Success:
		return styles.Current.Success
	case Failure:
		return styles.Current.Error
	case Warning:
		return styles.Current.Highlight
	default:
		return styles.Current.TextMuted
	}
}
