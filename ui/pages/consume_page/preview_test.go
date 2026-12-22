package consume_page

import (
	"errors"
	"fmt"
	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/serdes"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/clipper"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
)

func TestRecordPreview(t *testing.T) {
	newPage := func() *Model {
		topic := &kadmin.ListedTopic{Name: "orders", PartitionCount: 1}
		page, _ := New(testConfig(), kadmin.NewMockKadmin(), nil, kadmin.NewDefaultReadDetails(topic), topic, false, tabs.NewMockTopicsTabNavigator())
		m := page.(*Model)
		now := time.Now()
		m.Update(kadmin.ConsumerRecordReceived{Records: []kadmin.ConsumerRecord{
			{Key: "k1", Offset: 1, Timestamp: now, Payload: serdes.DesData{Value: `{"order":"first-order"}`}},
			{Key: "k2", Offset: 2, Timestamp: now.Add(time.Second), Payload: serdes.DesData{Value: `{"order":"second-order"}`}},
		}})
		return m
	}
	view := func(m *Model, width int) string {
		ktx := tests.NewKontext(tests.WithWindowWidth(width))
		return ansi.Strip(m.View(ktx, tests.Renderer))
	}
	// update passes msg and completes the background rendering of the preview it requests
	update := func(m *Model, msg tea.Msg) {
		for _, msg := range tests.ExecuteBatchCmd(m.Update(msg)) {
			if rendered, ok := msg.(previewRenderedMsg); ok {
				m.Update(rendered)
			}
		}
	}

	t.Run("previews the selected record in wide windows", func(t *testing.T) {
		m := newPage()

		// sorted by timestamp descending, the newest record is selected first
		render := view(m, 160)
		assert.Contains(t, render, "Preview · Plain Json")
		assert.Contains(t, render, `"second-order"`)
		assert.NotContains(t, render, `"first-order"`)

		update(m, tests.Key(tea.KeyDown))
		render = view(m, 160)
		assert.Contains(t, render, `"first-order"`)
	})

	t.Run("renders the preview in the background with a spinner", func(t *testing.T) {
		m := newPage()
		view(m, 160)

		cmd := m.Update(tests.Key(tea.KeyDown))

		assert.Contains(t, view(m, 160), "Rendering …")
		for _, msg := range tests.ExecuteBatchCmd(cmd) {
			if rendered, ok := msg.(previewRenderedMsg); ok {
				m.Update(rendered)
			}
		}
		render := view(m, 160)
		assert.Contains(t, render, `"first-order"`)
		assert.NotContains(t, render, "Rendering")

		// rendered previews are cached
		update(m, tests.Key(tea.KeyUp))
		assert.Nil(t, m.Update(tests.Key(tea.KeyDown)), "no rendering requested")
		assert.Contains(t, view(m, 160), `"first-order"`)
	})

	t.Run("renders only the visible part of large payloads", func(t *testing.T) {
		var items []string
		for i := 0; i < 5000; i++ {
			items = append(items, fmt.Sprintf(`{"n":%d}`, i))
		}

		rendered := renderPreview("[" + strings.Join(items, ",") + "]")

		assert.Equal(t, previewMaxLines, strings.Count(rendered, "\n")+1)
	})

	t.Run("fits the window", func(t *testing.T) {
		for _, line := range strings.Split(view(newPage(), 160), "\n") {
			assert.LessOrEqual(t, lipgloss.Width(line), 160, line)
		}
	})

	t.Run("hides the preview in narrow windows", func(t *testing.T) {
		render := view(newPage(), 120)

		assert.NotContains(t, render, "Preview")
		assert.NotContains(t, render, `"second-order"`)
	})

	t.Run("c copies the previewed record", func(t *testing.T) {
		m := newPage()
		var copied string
		m.clipWriter = &clipper.MockClipper{WriteFunc: func(text string) error {
			copied = text
			return nil
		}}
		view(m, 160)
		assert.Contains(t, m.Shortcuts(), statusbar.Shortcut{Name: "Copy Record", Keybinding: "c"})

		m.Update(tests.Key('c'))

		assert.JSONEq(t, `{"order":"second-order"}`, copied)
		assert.NotContains(t, copied, "\x1b", "no color codes")
		assert.Contains(t, view(m, 160), "Preview · Plain Json · copied ✓")

		// the status belongs to the copied record only
		m.Update(tests.Key(tea.KeyDown))
		assert.NotContains(t, view(m, 160), "copied")
	})

	t.Run("shows copy errors", func(t *testing.T) {
		m := newPage()
		m.clipWriter = &clipper.MockClipper{WriteFunc: func(string) error { return errors.New("no clipboard") }}
		view(m, 160)

		m.Update(tests.Key('c'))

		assert.Contains(t, view(m, 160), "copy failed: no clipboard")
	})

	t.Run("c copies without preview, showing the status in the records title", func(t *testing.T) {
		m := newPage()
		copied := ""
		m.clipWriter = &clipper.MockClipper{WriteFunc: func(text string) error {
			copied = text
			return nil
		}}
		view(m, 120)
		assert.Contains(t, m.Shortcuts(), statusbar.Shortcut{Name: "Copy Record", Keybinding: "c"})

		m.Update(tests.Key('c'))

		assert.JSONEq(t, `{"order":"second-order"}`, copied)
		assert.Contains(t, view(m, 120), "copied ✓")
	})

	t.Run("p hides and shows the preview, saving it", func(t *testing.T) {
		m := newPage()
		view(m, 160)
		assert.Contains(t, m.Shortcuts(), statusbar.Shortcut{Name: "Hide Preview", Keybinding: "p"})

		m.Update(tests.Key('p'))

		assert.True(t, m.config.RecordsPreview.Hidden)
		render := view(m, 160)
		assert.NotContains(t, render, "Preview")
		assert.NotContains(t, render, `"second-order"`)
		assert.Contains(t, m.Shortcuts(), statusbar.Shortcut{Name: "Show Preview", Keybinding: "p"})

		m.Update(tests.Key('p'))

		assert.False(t, m.config.RecordsPreview.Hidden)
		assert.Contains(t, view(m, 160), `"second-order"`)
	})

	t.Run("P moves the preview to the bottom and back, saving it", func(t *testing.T) {
		m := newPage()
		view(m, 160)
		assert.Contains(t, m.Shortcuts(), statusbar.Shortcut{Name: "Preview at Bottom", Keybinding: "P"})

		m.Update(tests.Key('P'))

		assert.Equal(t, config.PreviewBottom, m.config.RecordsPreview.Position)
		assert.Contains(t, m.Shortcuts(), statusbar.Shortcut{Name: "Preview on Right", Keybinding: "P"})

		m.Update(tests.Key('P'))

		assert.Equal(t, config.PreviewRight, m.config.RecordsPreview.Position)
	})

	t.Run("P shows a hidden preview", func(t *testing.T) {
		m := newPage()
		view(m, 160)
		m.Update(tests.Key('p'))

		m.Update(tests.Key('P'))

		assert.False(t, m.config.RecordsPreview.Hidden)
		assert.True(t, m.config.RecordsPreview.AtBottom())
	})

	t.Run("previews at the bottom below the records, also in narrow windows", func(t *testing.T) {
		m := newPage()
		m.config.SetRecordsPreview(config.RecordsPreview{Position: config.PreviewBottom})

		render := view(m, 120)

		lines := strings.Split(render, "\n")
		recordsLine, previewLine := -1, -1
		for i, line := range lines {
			if strings.Contains(line, "Records") && recordsLine < 0 {
				recordsLine = i
			}
			if strings.Contains(line, "Preview · Plain Json") {
				previewLine = i
			}
		}
		assert.Greater(t, previewLine, recordsLine, "the preview is below the records")
		assert.Contains(t, render, `"second-order"`)
		assert.LessOrEqual(t, len(lines), 100, "fits the window height")
		for _, line := range lines {
			assert.LessOrEqual(t, lipgloss.Width(line), 120, line)
		}
	})

	t.Run("hides the preview at the bottom in low windows", func(t *testing.T) {
		m := newPage()
		m.config.SetRecordsPreview(config.RecordsPreview{Position: config.PreviewBottom})
		ktx := tests.NewKontext(tests.WithWindowWidth(160))
		ktx.AvailableHeight = 15

		render := ansi.Strip(m.View(ktx, tests.Renderer))

		assert.NotContains(t, render, "Preview")
	})
}
