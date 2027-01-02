package kcon_config_page

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/jonas-grgt/ktea/kcadmin"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/clipper"
	"github.com/jonas-grgt/ktea/ui/tabs"
)

const connectorConfig = "{\n  \"tasks.max\": \"1\",\n  \"topics\": \"orders\"\n}"

func newPage(clip clipper.Writer) *Model {
	page, _ := New(tabs.NewMockKConTabNavigator(), kcadmin.NewMock(), clip, nil, "my-connect", "my-sink", false)
	page.types.Add(map[string]string{"tasks.max": "INT", "topics": "LIST", "query": "STRING"})
	return page
}

func render(page *Model) string {
	return page.View(tests.NewKontext(), tests.Renderer)
}

func TestReadsTheConfigOfTheConnector(t *testing.T) {
	_, cmd := New(tabs.NewMockKConTabNavigator(), kcadmin.NewMock(), clipper.NewMock(), nil, "my-connect", "my-sink", false)

	assert.Equal(t, kcadmin.ReadConfigCalledMsg{Name: "my-sink"}, cmd())
}

func TestShowsTheConfigAsHighlightedJson(t *testing.T) {
	page := newPage(clipper.NewMock())
	page.Update(kcadmin.ConfigReadingStartedMsg{})
	assert.Contains(t, ansi.Strip(render(page)), "Loading config")

	page.Update(kcadmin.ConfigReadMsg{Config: connectorConfig})

	view := render(page)
	assert.NotContains(t, view, "Loading config")
	assert.Contains(t, ansi.Strip(view), `"topics": "orders"`)
	line := strings.Split(ui.PrettyPrintJson(connectorConfig), "\n")[2]
	assert.Contains(t, line, "\x1b[", "the line is highlighted")
	assert.Contains(t, view, strings.ReplaceAll(line, "\t", "    "))
}

func TestThePageKeepsItsSizeWhenTheConfigArrives(t *testing.T) {
	page := newPage(clipper.NewMock())
	first := lipgloss.Height(render(page))
	page.Update(kcadmin.ConfigReadingStartedMsg{})
	loading := render(page)

	page.Update(kcadmin.ConfigReadMsg{Config: connectorConfig})
	loaded := render(page)

	assert.Equal(t, first, lipgloss.Height(loaded))
	assert.Equal(t, lipgloss.Height(loading), lipgloss.Height(loaded))
	assert.Equal(t, lipgloss.Width(loading), lipgloss.Width(loaded))
}

func TestLongValuesAreWrapped(t *testing.T) {
	page := newPage(clipper.NewMock())
	page.Update(kcadmin.ConfigReadMsg{Config: `{"query": "` + strings.Repeat("x", 250) + `end"}`})

	assert.Contains(t, ansi.Strip(render(page)), `end"`)
}

func TestShowsWhyTheConfigCouldNotBeRead(t *testing.T) {
	page := newPage(clipper.NewMock())
	page.Update(kcadmin.ConfigReadingStartedMsg{})

	page.Update(kcadmin.ConfigReadingErrMsg{Err: errors.New("not found (404)")})

	assert.Contains(t, ansi.Strip(render(page)), "Unable to read config: not found (404)")
	assert.NotContains(t, ansi.Strip(render(page)), "Loading config")
}

func TestDropsTheConfigOfAnotherPage(t *testing.T) {
	other := newPage(clipper.NewMock())
	page := newPage(clipper.NewMock())

	page.Update(kcadmin.ConfigReadMsg{Config: connectorConfig, ReqID: other.req.Current()})

	assert.Empty(t, page.config)
}

func TestCopy(t *testing.T) {
	var copied string
	clip := clipper.NewMock()
	clip.WriteFunc = func(text string) error { copied = text; return nil }
	page := newPage(clip)
	assert.Nil(t, page.Update(tests.Key('c')), "there is nothing to copy yet")

	page.Update(kcadmin.ConfigReadMsg{Config: connectorConfig})
	page.Update(page.Update(tests.Key('c'))())

	assert.Equal(t, connectorConfig, copied)
	assert.Contains(t, ansi.Strip(render(page)), "Config copied")
}

func TestEscGoesBackToTheConnectors(t *testing.T) {
	assert.Equal(t, tabs.ToConnectorsPageCalledMsg{}, newPage(clipper.NewMock()).Update(tests.Key(tea.KeyEsc))())
}
