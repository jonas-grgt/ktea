package topics_tab

import (
	"errors"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
)

func TestTopicListingReachesTopicsPageWhileAnotherPageIsActive(t *testing.T) {
	ktx := tests.NewKontext()

	t.Run("listing error", func(t *testing.T) {
		m, _ := New(ktx, kadmin.NewMockKadmin(), statusbar.New())
		m.ToCreateTopicPage()

		m.Update(kadmin.TopicListedErrorMsg{Err: errors.New("cluster unreachable")})

		m.ToTopicsPage(false)
		render := ansi.Strip(m.View(ktx, tests.Renderer))
		assert.Contains(t, render, "cluster unreachable")
		assert.NotContains(t, render, "Loading Topics")
	})

	t.Run("listed topics", func(t *testing.T) {
		m, _ := New(ktx, kadmin.NewMockKadmin(), statusbar.New())
		m.ToCreateTopicPage()

		m.Update(kadmin.TopicsListedMsg{Topics: []kadmin.ListedTopic{{Name: "orders", PartitionCount: 1}}})

		m.ToTopicsPage(false)
		assert.Contains(t, ansi.Strip(m.View(ktx, tests.Renderer)), "orders")
	})
}
