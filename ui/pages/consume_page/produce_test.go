package consume_page

import (
	"fmt"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/serdes"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
)

func TestProduceFromTheRecordsList(t *testing.T) {
	topic := &kadmin.ListedTopic{Name: "orders", PartitionCount: 3}
	newPage := func() *Model {
		page, _ := New(testConfig(), kadmin.NewMockKadmin(), nil, kadmin.NewDefaultReadDetails(topic), topic, false,
			tabs.NewMockTopicsTabNavigator())
		m := page.(*Model)
		var records []kadmin.ConsumerRecord
		for i := 0; i < 3; i++ {
			records = append(records, kadmin.ConsumerRecord{
				Key:       fmt.Sprintf("key-%d", i),
				Payload:   serdes.DesData{Value: "{}"},
				Offset:    int64(i),
				Timestamp: time.Now(),
			})
		}
		m.Update(kadmin.ConsumerRecordReceived{Records: records})
		m.View(tests.NewKontext(), tests.Renderer)
		return m
	}

	t.Run("C-p opens the publish page of the topic", func(t *testing.T) {
		m := newPage()

		cmd := m.Update(tests.Ctrl('p'))

		assert.Equal(t, tabs.ToPublishPageCalledMsg{Topic: topic}, cmd())
	})

	t.Run("C-p does nothing while the sort bar is open", func(t *testing.T) {
		m := newPage()
		m.Update(tests.Key(tea.KeyF3))

		msgs := tests.ExecuteBatchCmd(m.Update(tests.Ctrl('p')))

		assert.NotContains(t, msgs, tabs.ToPublishPageCalledMsg{Topic: topic})
		assert.True(t, m.cmdBar.IsSorting(), "the sort bar stays open")
	})

	t.Run("C-p does nothing while the search is open", func(t *testing.T) {
		m := newPage()
		m.Update(tests.Key('/'))
		assert.NotNil(t, m.search)

		cmd := m.Update(tests.Ctrl('p'))

		if cmd != nil {
			assert.NotEqual(t, tabs.ToPublishPageCalledMsg{Topic: topic}, cmd())
		}
		assert.NotNil(t, m.search, "the search stays open")
	})

	t.Run("C-p works without records", func(t *testing.T) {
		page, _ := New(testConfig(), kadmin.NewMockKadmin(), nil, kadmin.NewDefaultReadDetails(topic), topic, false,
			tabs.NewMockTopicsTabNavigator())
		page.Update(kadmin.EmptyTopicMsg{})

		assert.Equal(t, tabs.ToPublishPageCalledMsg{Topic: topic}, page.Update(tests.Ctrl('p'))())
	})
}
