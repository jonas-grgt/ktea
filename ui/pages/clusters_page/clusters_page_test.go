package clusters_page

import (
	tea "charm.land/bubbletea/v2"
	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/stretchr/testify/assert"
	"testing"
)

// Bubbletea runs a tea.Cmd on its own goroutine while Update and View run on the event loop,
// so a command must not read or change the page or the config (issue #20).
func TestSwitchCluster(t *testing.T) {
	newPage := func(checker kadmin.ConnChecker) (*Model, *kontext.ProgramKtx) {
		ktx := tests.NewKontext(tests.WithConfig(&config.Config{
			ConfigIO: &config.InMemoryConfigIO{},
			Clusters: []config.Cluster{{Name: "prd", Active: true}, {Name: "tst"}},
		}))
		page, _ := New(ktx, checker)
		m := page.(*Model)
		m.View(ktx, tests.Renderer)
		return m, ktx
	}

	t.Run("checks the connection to the cluster selected when switching", func(t *testing.T) {
		var checked []string
		m, ktx := newPage(func(c *config.Cluster) tea.Msg {
			checked = append(checked, c.Name)
			return nil
		})
		m.Update(tests.Key(tea.KeyDown))
		m.View(ktx, tests.Renderer)

		cmd := m.Update(tests.Key(tea.KeyEnter))
		// the selection changes before bubbletea gets to run the command
		m.Update(tests.Key(tea.KeyUp))
		m.View(ktx, tests.Renderer)
		run(cmd)

		assert.Equal(t, []string{"tst"}, checked)
	})

	t.Run("switches on the event loop, not in a command", func(t *testing.T) {
		m, ktx := newPage(kadmin.MockConnChecker)
		m.Update(tests.Key(tea.KeyDown))
		m.View(ktx, tests.Renderer)

		cmd := m.Update(kadmin.ConnCheckSucceededMsg{Cluster: ktx.Config().FindClusterByName("tst")})

		assert.Equal(t, "tst", ktx.Config().ActiveCluster().Name)

		rows := m.createRows()
		msgs := run(cmd)

		assert.Contains(t, msgs, ClusterSwitchedMsg{Cluster: ktx.Config().ActiveCluster()})
		assert.Equal(t, rows, m.rows, "the command changed the rows")
		assert.Equal(t, "tst", ktx.Config().ActiveCluster().Name, "the command changed the config")
	})

	t.Run("switches to the checked cluster when the selection moved during the check", func(t *testing.T) {
		m, ktx := newPage(kadmin.MockConnChecker)
		checked := &config.Cluster{Name: "tst"}
		m.Update(tests.Key(tea.KeyDown))
		m.View(ktx, tests.Renderer)

		m.Update(tests.Key(tea.KeyEnter))
		// the cursor moves back to prd before the check of tst has started
		m.Update(tests.Key(tea.KeyUp))
		m.View(ktx, tests.Renderer)
		assert.Equal(t, "prd", *m.SelectedCluster())
		m.Update(kadmin.ConnCheckStartedMsg{Cluster: checked})

		cmd := m.Update(kadmin.ConnCheckSucceededMsg{Cluster: checked})

		assert.Equal(t, "tst", ktx.Config().ActiveCluster().Name)
		assert.Contains(t, run(cmd), ClusterSwitchedMsg{Cluster: ktx.Config().ActiveCluster()})
	})

	t.Run("does not switch when the checked cluster has been deleted", func(t *testing.T) {
		m, ktx := newPage(kadmin.MockConnChecker)

		cmd := m.Update(kadmin.ConnCheckSucceededMsg{Cluster: &config.Cluster{Name: "gone"}})

		assert.Equal(t, "prd", ktx.Config().ActiveCluster().Name)
		for _, msg := range run(cmd) {
			assert.IsNotType(t, ClusterSwitchedMsg{}, msg)
		}
	})
}

// run runs cmd and the commands it batches, like bubbletea does, and returns their messages.
func run(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		var msgs []tea.Msg
		for _, c := range batch {
			msgs = append(msgs, run(c)...)
		}
		return msgs
	}
	return []tea.Msg{msg}
}
