package pages

import (
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
)

type Page interface {
	ui.View
	statusbar.Provider
}
