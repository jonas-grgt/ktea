package consume_page

import (
	"context"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/serdes"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConsumptionPage(t *testing.T) {
	t.Run("Display empty topic message and adjusted shortcuts", func(t *testing.T) {
		m, _ := New(testConfig(),
			kadmin.NewMockKadmin(),
			nil,
			kadmin.ReadDetails{},
			&kadmin.ListedTopic{},
			false,
			tabs.NewMockTopicsTabNavigator(),
		)

		m.Update(kadmin.EmptyTopicMsg{})

		render := ansi.Strip(m.View(tests.NewKontext(), tests.Renderer))

		assert.Contains(t, render, "Empty topic")

		assert.Equal(t, []statusbar.Shortcut{
			{"Search", "/"},
			{"Advanced Search", "C-f"},
			{"Produce", "C-p"},
			{"Go Back", "esc"},
		}, m.Shortcuts())
	})

	t.Run("Display adjusted shortcuts when consuming", func(t *testing.T) {
		m, _ := New(testConfig(),
			kadmin.NewMockKadmin(),
			nil,
			kadmin.ReadDetails{},
			&kadmin.ListedTopic{},
			false,
			tabs.NewMockTopicsTabNavigator(),
		)

		m.Update(&kadmin.ReadingStartedMsg{})

		assert.Equal(t, []statusbar.Shortcut{
			{"View Record", "enter"},
			{"Stop consuming", "F2"},
			{"New Search", "/"},
			{"Produce", "C-p"},
			{"Go Back", "esc"},
		}, m.Shortcuts())
	})

	t.Run("records can be browsed and opened while reading", func(t *testing.T) {
		navigator := tabs.NewMockTopicsTabNavigator()
		topic := &kadmin.ListedTopic{Name: "orders", PartitionCount: 1}
		page, _ := New(testConfig(), kadmin.NewMockKadmin(), nil, kadmin.NewDefaultReadDetails(topic), topic, false, navigator)
		m := page.(*Model)
		now := time.Now()
		m.Update(&kadmin.ReadingStartedMsg{})
		m.Update(kadmin.ConsumerRecordReceived{Records: []kadmin.ConsumerRecord{
			{Key: "k1", Offset: 1, Timestamp: now},
			{Key: "k2", Offset: 2, Timestamp: now.Add(time.Second)},
		}})
		m.View(tests.NewKontext(), tests.Renderer)

		// sorted by timestamp descending: k2, k1
		m.Update(tests.Key(tea.KeyDown))
		m.View(tests.NewKontext(), tests.Renderer)
		assert.Equal(t, "k1", m.selectedRecord().Key)

		// a newer record arriving above keeps k1 selected
		m.Update(kadmin.ConsumerRecordReceived{Records: []kadmin.ConsumerRecord{
			{Key: "k3", Offset: 3, Timestamp: now.Add(2 * time.Second)},
		}})
		m.View(tests.NewKontext(), tests.Renderer)
		assert.Equal(t, "k1", m.selectedRecord().Key)

		msgs := tests.ExecuteBatchCmd(m.Update(tests.Key(tea.KeyEnter)))
		require.Len(t, msgs, 1)
		assert.Equal(t, "k1", msgs[0].(tabs.ToRecordDetailsPageCalledMsg).Details.Record.Key)
	})

	t.Run("a new search can be started while reading", func(t *testing.T) {
		topic := &kadmin.ListedTopic{Name: "orders", PartitionCount: 1}
		page, _ := New(testConfig(), kadmin.NewMockKadmin(), nil, kadmin.NewDefaultReadDetails(topic), topic, false, tabs.NewMockTopicsTabNavigator())
		m := page.(*Model)
		m.Update(&kadmin.ReadingStartedMsg{})

		m.Update(tests.Key('/'))

		assert.NotNil(t, m.search)
	})

	t.Run("Title contains topic", func(t *testing.T) {
		m, _ := New(testConfig(),
			kadmin.NewMockKadmin(),
			nil,
			kadmin.ReadDetails{
				TopicName:       "topic-name",
				PartitionToRead: nil,
				StartPoint:      0,
				Limit:           0,
				Filter:          nil,
			},
			&kadmin.ListedTopic{},
			false,
			tabs.NewMockTopicsTabNavigator(),
		)

		m.Update(&kadmin.ReadingStartedMsg{})

		assert.Equal(t, "Topics / topic-name / Records", m.Title())
	})

	t.Run("Display msg when no records found for given criteria", func(t *testing.T) {
		m, _ := New(testConfig(),
			kadmin.NewMockKadmin(),
			nil,
			kadmin.ReadDetails{},
			&kadmin.ListedTopic{},
			false,
			tabs.NewMockTopicsTabNavigator(),
		)

		m.Update(kadmin.NoRecordsFound{})

		render := ansi.Strip(m.View(tests.NewKontext(), tests.Renderer))

		assert.Contains(t, render, "No records found for the given criteria")

		assert.Equal(t, []statusbar.Shortcut{
			{"Search", "/"},
			{"Advanced Search", "C-f"},
			{"Produce", "C-p"},
			{"Go Back", "esc"},
		}, m.Shortcuts())
	})

	t.Run("Display msg when the filter matches none of the records read", func(t *testing.T) {
		m, _ := New(testConfig(),
			kadmin.NewMockKadmin(), nil,
			kadmin.ReadDetails{StartPoint: kadmin.MostRecent, Limit: 500},
			&kadmin.ListedTopic{},
			false,
			tabs.NewMockTopicsTabNavigator(),
		)

		// the topic holds fewer records than the limit
		scanned := &atomic.Int64{}
		scanned.Store(320)
		m.Update(&kadmin.ReadingStartedMsg{Scanned: scanned})
		m.Update(kadmin.ConsumptionEndedMsg{})

		render := ansi.Strip(m.View(tests.NewKontext(), tests.Renderer))

		assert.Contains(t, render, "No records found for the given criteria")
		assert.Contains(t, render, "Scanned the 320 most recent records")
	})

	t.Run("Describe where the search started", func(t *testing.T) {
		since := time.Date(2026, 12, 1, 8, 30, 0, 0, time.Local)
		for sp, expected := range map[kadmin.StartPoint]string{
			kadmin.Beginning:                    "Scanned 100 records, starting from the oldest offset",
			kadmin.MostRecent:                   "Scanned the 100 most recent records",
			kadmin.Today:                        "Scanned the 100 most recent records since today",
			kadmin.Yesterday:                    "Scanned the 100 most recent records since yesterday",
			kadmin.Last7Days:                    "Scanned the 100 most recent records since a week ago",
			kadmin.Live:                         "Searched the records published while consuming live",
			kadmin.StartPoint(since.UnixMilli()): "Scanned the 100 most recent records since 2026-12-01 08:30:00",
		} {
			assert.Equal(t, expected, searchedRange(kadmin.ReadDetails{StartPoint: sp, Limit: 100}, 100))
		}
	})

	t.Run("Keep the records when the consumption ends", func(t *testing.T) {
		m, _ := New(testConfig(),
			kadmin.NewMockKadmin(), nil,
			kadmin.ReadDetails{},
			&kadmin.ListedTopic{},
			false,
			tabs.NewMockTopicsTabNavigator(),
		)

		m.Update(&kadmin.ReadingStartedMsg{})
		m.Update(kadmin.ConsumerRecordReceived{Records: []kadmin.ConsumerRecord{{Key: "key-1", Timestamp: time.Now()}}})
		m.Update(kadmin.ConsumptionEndedMsg{})

		render := ansi.Strip(m.View(tests.NewKontext(), tests.Renderer))

		assert.NotContains(t, render, "No records found")
		assert.Contains(t, render, "key-1")
	})

	t.Run("null keys are rendered as <null>", func(t *testing.T) {
		m, _ := New(testConfig(),
			kadmin.NewMockKadmin(),
			nil,
			kadmin.ReadDetails{},
			&kadmin.ListedTopic{},
			false,
			tabs.NewMockTopicsTabNavigator(),
		)

		var (
			records []kadmin.ConsumerRecord
			now     = time.Now()
		)
		for i := 0; i < 10; i++ {
			records = append(records, kadmin.ConsumerRecord{
				Key:       "",
				Payload:   serdes.DesData{},
				Err:       nil,
				Partition: 0,
				Offset:    int64(i),
				Headers:   nil,
				Timestamp: now.Add(time.Duration(i) * time.Second),
			})
		}
		m.Update(kadmin.ConsumerRecordReceived{
			Records: records,
		})

		render := ansi.Strip(m.View(tests.NewKontext(), tests.Renderer))

		count := strings.Count(render, "<null>")
		assert.Equal(t, 10, count, "expected <null> to appear 10 times")
	})

	t.Run("Default sort by Timestamp Desc", func(t *testing.T) {
		m, _ := New(testConfig(),
			kadmin.NewMockKadmin(),
			nil,
			kadmin.ReadDetails{},
			&kadmin.ListedTopic{},
			false,
			tabs.NewMockTopicsTabNavigator(),
		)

		var records []kadmin.ConsumerRecord
		now := time.Date(2024, time.January, 1, 0, 0, 0, 0, time.UTC)
		for i := 0; i < 10; i++ {
			records = append(records, kadmin.ConsumerRecord{
				Key:       fmt.Sprintf("key-%d", i),
				Payload:   serdes.DesData{},
				Err:       nil,
				Partition: 0,
				Offset:    int64(i),
				Headers:   nil,
				Timestamp: now.Add(time.Duration(i) * time.Second),
			})
		}
		m.Update(kadmin.ConsumerRecordReceived{
			Records: records,
		})

		render := ansi.Strip(m.View(tests.NewKontext(), tests.Renderer))

		assert.Contains(t, render, "▼ Timestamp")

		t1Idx := strings.Index(render, "2024-01-01 00:00:09")
		t2Idx := strings.Index(render, "2024-01-01 00:00:08")
		t3Idx := strings.Index(render, "2024-01-01 00:00:07")
		t4Idx := strings.Index(render, "2024-01-01 00:00:06")
		t5Idx := strings.Index(render, "2024-01-01 00:00:00")

		assert.Less(t, t1Idx, t2Idx)
		assert.Less(t, t2Idx, t3Idx)
		assert.Less(t, t3Idx, t4Idx)
		assert.Less(t, t4Idx, t5Idx)
	})

	t.Run("F2 Cancels consumption", func(t *testing.T) {
		m, _ := New(testConfig(),
			kadmin.NewMockKadmin(),
			nil,
			kadmin.ReadDetails{},
			&kadmin.ListedTopic{},
			false,
			tabs.NewMockTopicsTabNavigator(),
		)

		originalCancel := m.(*Model).cancelConsumption
		var cancelCalled bool
		m.(*Model).cancelConsumption = func() {
			cancelCalled = true
			originalCancel()
		}

		var records []kadmin.ConsumerRecord
		now := time.Date(2024, time.January, 1, 0, 0, 0, 0, time.UTC)
		for i := 0; i < 10; i++ {
			records = append(records, kadmin.ConsumerRecord{
				Key:       fmt.Sprintf("key-%d", i),
				Payload:   serdes.DesData{},
				Err:       nil,
				Partition: 0,
				Offset:    int64(i),
				Headers:   nil,
				Timestamp: now.Add(time.Duration(i) * time.Second),
			})
		}
		m.Update(kadmin.ConsumerRecordReceived{
			Records: records,
		})

		cmd := m.Update(tests.Key(tea.KeyF2))

		msgs := tests.ExecuteBatchCmd(cmd)

		assert.True(t, cancelCalled, "expected cancelConsumption to be called")
		assert.Len(t, msgs, 1)
		assert.IsType(t, kadmin.ConsumptionEndedMsg{}, msgs[0])
	})

	t.Run("esc", func(t *testing.T) {
		t.Run("goes back to topics page when live consuming", func(t *testing.T) {
			m, _ := New(testConfig(),
				kadmin.NewMockKadmin(),
				nil,
				kadmin.ReadDetails{
					TopicName:       "topic1",
					PartitionToRead: []int{0},
					StartPoint:      kadmin.Live,
					Limit:           500,
					Filter:          &kadmin.Filter{},
				},
				&kadmin.ListedTopic{},
				false,
				tabs.NewMockTopicsTabNavigator(),
			)

			originalCancel := m.(*Model).cancelConsumption
			var cancelCalled bool
			m.(*Model).cancelConsumption = func() {
				cancelCalled = true
				originalCancel()
			}

			var records []kadmin.ConsumerRecord
			now := time.Date(2024, time.January, 1, 0, 0, 0, 0, time.UTC)
			for i := 0; i < 10; i++ {
				records = append(records, kadmin.ConsumerRecord{
					Key:       fmt.Sprintf("key-%d", i),
					Payload:   serdes.DesData{},
					Err:       nil,
					Partition: 0,
					Offset:    int64(i),
					Headers:   nil,
					Timestamp: now.Add(time.Duration(i) * time.Second),
				})
			}
			m.Update(kadmin.ConsumerRecordReceived{
				Records: records,
			})

			cmd := m.Update(tests.Key(tea.KeyEsc))

			msgs := tests.ExecuteBatchCmd(cmd)

			assert.True(t, cancelCalled, "expected cancelConsumption to be called")
			assert.Len(t, msgs, 1)
			assert.IsType(t, tabs.ToTopicsPageCalledMsg{}, msgs[0])
		})

		t.Run("goes back to topics page when origin was topics page", func(t *testing.T) {
			m, _ := New(testConfig(),
				kadmin.NewMockKadmin(),
				nil,
				kadmin.ReadDetails{
					TopicName:       "topic1",
					PartitionToRead: []int{0},
					StartPoint:      kadmin.Yesterday,
					Limit:           500,
					Filter:          &kadmin.Filter{},
				},
				&kadmin.ListedTopic{},
				false,
				tabs.NewMockTopicsTabNavigator(),
			)

			originalCancel := m.(*Model).cancelConsumption
			var cancelCalled bool
			m.(*Model).cancelConsumption = func() {
				cancelCalled = true
				originalCancel()
			}

			var records []kadmin.ConsumerRecord
			now := time.Date(2024, time.January, 1, 0, 0, 0, 0, time.UTC)
			for i := 0; i < 10; i++ {
				records = append(records, kadmin.ConsumerRecord{
					Key:       fmt.Sprintf("key-%d", i),
					Payload:   serdes.DesData{},
					Err:       nil,
					Partition: 0,
					Offset:    int64(i),
					Headers:   nil,
					Timestamp: now.Add(time.Duration(i) * time.Second),
				})
			}
			m.Update(kadmin.ConsumerRecordReceived{
				Records: records,
			})

			cmd := m.Update(tests.Key(tea.KeyEsc))

			msgs := tests.ExecuteBatchCmd(cmd)

			assert.True(t, cancelCalled, "expected cancelConsumption to be called")
			assert.Len(t, msgs, 1)
			assert.IsType(t, tabs.ToTopicsPageCalledMsg{}, msgs[0])
		})
	})

	t.Run("F3 shows sort bar", func(t *testing.T) {
		m, _ := New(testConfig(),
			kadmin.NewMockKadmin(),
			nil,
			kadmin.ReadDetails{},
			&kadmin.ListedTopic{},
			false,
			tabs.NewMockTopicsTabNavigator(),
		)

		var records []kadmin.ConsumerRecord
		now := time.Date(2024, time.January, 1, 0, 0, 0, 0, time.UTC)
		for i := 0; i < 10; i++ {
			records = append(records, kadmin.ConsumerRecord{
				Key:       fmt.Sprintf("key-%d", i),
				Payload:   serdes.DesData{},
				Err:       nil,
				Partition: 0,
				Offset:    int64(i),
				Headers:   nil,
				Timestamp: now.Add(time.Duration(i) * time.Second),
			})
		}
		m.Update(kadmin.ConsumerRecordReceived{
			Records: records,
		})

		m.Update(tests.Key(tea.KeyF3))

		render := ansi.Strip(m.View(tests.NewKontext(), tests.Renderer))

		assert.Contains(t, render, "▼ Timestamp")
	})

	t.Run("Sort by Key", func(t *testing.T) {
		m, _ := New(testConfig(),
			kadmin.NewMockKadmin(),
			nil,
			kadmin.ReadDetails{},
			&kadmin.ListedTopic{},
			false,
			tabs.NewMockTopicsTabNavigator(),
		)

		var records []kadmin.ConsumerRecord
		now := time.Date(2024, time.January, 1, 0, 0, 0, 0, time.UTC)
		for i := 0; i < 10; i++ {
			records = append(records, kadmin.ConsumerRecord{
				Key:       fmt.Sprintf("key-%d", i),
				Payload:   serdes.DesData{},
				Err:       nil,
				Partition: 0,
				Offset:    int64(i),
				Headers:   nil,
				Timestamp: now.Add(time.Duration(i) * time.Second),
			})
		}
		m.Update(kadmin.ConsumerRecordReceived{
			Records: records,
		})

		m.Update(tests.Key(tea.KeyF3))
		m.Update(tests.Key(tea.KeyLeft))
		m.Update(tests.Key(tea.KeyEnter))

		render := ansi.Strip(m.View(tests.NewKontext(), tests.Renderer))

		assert.Contains(t, render, "▲ Key")

		t1Idx := strings.Index(render, "key-0")
		t2Idx := strings.Index(render, "key-1")
		t3Idx := strings.Index(render, "key-2")
		t4Idx := strings.Index(render, "key-3")
		t5Idx := strings.Index(render, "key-4")

		assert.Less(t, t1Idx, t2Idx)
		assert.Less(t, t2Idx, t3Idx)
		assert.Less(t, t3Idx, t4Idx)
		assert.Less(t, t4Idx, t5Idx)

		m.Update(tests.Key(tea.KeyEnter))

		render = ansi.Strip(m.View(tests.NewKontext(), tests.Renderer))

		assert.Contains(t, render, "▼ Key")

		t1Idx = strings.Index(render, "key-0")
		t2Idx = strings.Index(render, "key-1")
		t3Idx = strings.Index(render, "key-2")
		t4Idx = strings.Index(render, "key-3")
		t5Idx = strings.Index(render, "key-4")

		assert.Greater(t, t1Idx, t2Idx)
		assert.Greater(t, t2Idx, t3Idx)
		assert.Greater(t, t3Idx, t4Idx)
		assert.Greater(t, t4Idx, t5Idx)
	})

	t.Run("Sort by Partitions", func(t *testing.T) {
		m, _ := New(testConfig(),
			kadmin.NewMockKadmin(),
			nil,
			kadmin.ReadDetails{},
			&kadmin.ListedTopic{},
			false,
			tabs.NewMockTopicsTabNavigator(),
		)

		var records []kadmin.ConsumerRecord
		now := time.Date(2024, time.January, 1, 0, 0, 0, 0, time.UTC)
		for i := 0; i < 10; i++ {
			records = append(records, kadmin.ConsumerRecord{
				Key:       fmt.Sprintf("key-%d", i),
				Payload:   serdes.DesData{},
				Err:       nil,
				Partition: int64(i),
				Offset:    int64(i),
				Headers:   nil,
				Timestamp: now.Add(time.Duration(i) * time.Second),
			})
		}
		m.Update(kadmin.ConsumerRecordReceived{
			Records: records,
		})

		m.Update(tests.Key(tea.KeyF3))
		m.Update(tests.Key(tea.KeyRight))
		m.Update(tests.Key(tea.KeyEnter))

		render := ansi.Strip(m.View(tests.NewKontext(), tests.Renderer))

		assert.Contains(t, render, "▼ Partition")

		t1Idx := strings.Index(render, "key-0")
		t2Idx := strings.Index(render, "key-1")
		t3Idx := strings.Index(render, "key-2")
		t4Idx := strings.Index(render, "key-3")
		t5Idx := strings.Index(render, "key-4")

		assert.Greater(t, t1Idx, t2Idx)
		assert.Greater(t, t2Idx, t3Idx)
		assert.Greater(t, t3Idx, t4Idx)
		assert.Greater(t, t4Idx, t5Idx)

		m.Update(tests.Key(tea.KeyEnter))

		render = ansi.Strip(m.View(tests.NewKontext(), tests.Renderer))

		assert.Contains(t, render, "▲ Partition")

		t1Idx = strings.Index(render, "key-0")
		t2Idx = strings.Index(render, "key-1")
		t3Idx = strings.Index(render, "key-2")
		t4Idx = strings.Index(render, "key-3")
		t5Idx = strings.Index(render, "key-4")

		assert.Less(t, t1Idx, t2Idx)
		assert.Less(t, t2Idx, t3Idx)
		assert.Less(t, t3Idx, t4Idx)
		assert.Less(t, t4Idx, t5Idx)
	})

	t.Run("Sort by Size compares numbers", func(t *testing.T) {
		m, _ := New(testConfig(),
			kadmin.NewMockKadmin(),
			nil,
			kadmin.ReadDetails{},
			&kadmin.ListedTopic{},
			false,
			tabs.NewMockTopicsTabNavigator(),
		)
		m.Update(kadmin.ConsumerRecordReceived{
			Records: []kadmin.ConsumerRecord{
				{Key: "small", Offset: 1, RawValue: make([]byte, 900)},
				{Key: "large", Offset: 2, RawValue: make([]byte, 12_000)},
				{Key: "medium", Offset: 3, RawValue: make([]byte, 1_000)},
			},
		})

		m.Update(tests.Key(tea.KeyF3))
		for range 3 {
			m.Update(tests.Key(tea.KeyRight))
		}
		m.Update(tests.Key(tea.KeyEnter))
		render := ansi.Strip(m.View(tests.NewKontext(), tests.Renderer))

		assert.Contains(t, render, "▼ Size (B)")
		assert.Contains(t, render, "12,005")
		assert.Less(t, strings.Index(render, "large"), strings.Index(render, "medium"))
		assert.Less(t, strings.Index(render, "medium"), strings.Index(render, "small"))
	})

	t.Run("Sort by Offset", func(t *testing.T) {
		m, _ := New(testConfig(),
			kadmin.NewMockKadmin(),
			nil,
			kadmin.ReadDetails{},
			&kadmin.ListedTopic{},
			false,
			tabs.NewMockTopicsTabNavigator(),
		)

		var records []kadmin.ConsumerRecord
		now := time.Date(2024, time.January, 1, 0, 0, 0, 0, time.UTC)
		for i := 0; i < 10; i++ {
			records = append(records, kadmin.ConsumerRecord{
				Key:       fmt.Sprintf("key-%d", i),
				Payload:   serdes.DesData{},
				Err:       nil,
				Partition: int64(i),
				Offset:    int64(i),
				Headers:   nil,
				Timestamp: now.Add(time.Duration(i) * time.Second),
			})
		}
		m.Update(kadmin.ConsumerRecordReceived{
			Records: records,
		})

		m.Update(tests.Key(tea.KeyF3))
		m.Update(tests.Key(tea.KeyRight))
		m.Update(tests.Key(tea.KeyRight))
		m.Update(tests.Key(tea.KeyEnter))

		render := ansi.Strip(m.View(tests.NewKontext(), tests.Renderer))

		assert.Contains(t, render, "▼ Offset")

		t1Idx := strings.Index(render, "key-0")
		t2Idx := strings.Index(render, "key-1")
		t3Idx := strings.Index(render, "key-2")
		t4Idx := strings.Index(render, "key-3")
		t5Idx := strings.Index(render, "key-4")

		assert.Greater(t, t1Idx, t2Idx)
		assert.Greater(t, t2Idx, t3Idx)
		assert.Greater(t, t3Idx, t4Idx)
		assert.Greater(t, t4Idx, t5Idx)

		m.Update(tests.Key(tea.KeyEnter))

		render = ansi.Strip(m.View(tests.NewKontext(), tests.Renderer))

		assert.Contains(t, render, "▲ Offset")

		t1Idx = strings.Index(render, "key-0")
		t2Idx = strings.Index(render, "key-1")
		t3Idx = strings.Index(render, "key-2")
		t4Idx = strings.Index(render, "key-3")
		t5Idx = strings.Index(render, "key-4")

		assert.Less(t, t1Idx, t2Idx)
		assert.Less(t, t2Idx, t3Idx)
		assert.Less(t, t3Idx, t4Idx)
		assert.Less(t, t4Idx, t5Idx)
	})

	t.Run("Sorting toggles shortcuts", func(t *testing.T) {
		m, _ := New(testConfig(),
			kadmin.NewMockKadmin(),
			nil,
			kadmin.ReadDetails{},
			&kadmin.ListedTopic{},
			false,
			tabs.NewMockTopicsTabNavigator(),
		)

		var records []kadmin.ConsumerRecord
		now := time.Date(2024, time.January, 1, 0, 0, 0, 0, time.UTC)
		for i := 0; i < 10; i++ {
			records = append(records, kadmin.ConsumerRecord{
				Key:       fmt.Sprintf("key-%d", i),
				Payload:   serdes.DesData{},
				Err:       nil,
				Partition: int64(i),
				Offset:    int64(i),
				Headers:   nil,
				Timestamp: now.Add(time.Duration(i) * time.Second),
			})
		}
		m.Update(kadmin.ConsumerRecordReceived{
			Records: records,
		})

		assert.Equal(t, []statusbar.Shortcut{
			{"View Record", "enter"},
			{"Copy Record", "c"},
			{"Hide Preview", "p"},
			{"Preview at Bottom", "P"},
			{"Search", "/"},
			{"Advanced Search", "C-f"},
			{"Sort", "F3"},
			{"Produce", "C-p"},
			{"Go Back", "esc"},
		}, m.Shortcuts())

		m.Update(tests.Key(tea.KeyF3))

		assert.Equal(t, []statusbar.Shortcut{
			{"Cancel Sorting", "F3"},
			{"Select Sorting Column", "h/←/l/→"},
			{"Apply Sorting Column", "enter"},
		}, m.Shortcuts())
	})

	t.Run("Enter load consume details page", func(t *testing.T) {
		m, _ := New(testConfig(),
			kadmin.NewMockKadmin(),
			nil,
			kadmin.ReadDetails{
				TopicName: "topic1",
			},
			&kadmin.ListedTopic{Name: "topic1"},
			false,
			tabs.NewMockTopicsTabNavigator(),
		)

		var records []kadmin.ConsumerRecord
		now := time.Date(2024, time.January, 1, 0, 0, 0, 0, time.UTC)
		for i := 0; i < 10; i++ {
			records = append(records, kadmin.ConsumerRecord{
				Key:       fmt.Sprintf("key-%d", i),
				Payload:   serdes.DesData{},
				Err:       nil,
				Partition: int64(i),
				Offset:    int64(i),
				Headers:   nil,
				Timestamp: now.Add(time.Duration(i) * time.Second),
			})
		}
		m.Update(kadmin.ConsumerRecordReceived{
			Records: records,
		})

		m.View(tests.NewKontext(), tests.Renderer)

		cmd := m.Update(tests.Key(tea.KeyEnter))

		msgs := tests.ExecuteBatchCmd(cmd)
		assert.Len(t, msgs, 1)
		assert.IsType(t, tabs.ToRecordDetailsPageCalledMsg{}, msgs[0])
		msg := msgs[0].(tabs.ToRecordDetailsPageCalledMsg).Details
		assert.Equal(t, "key-9", msg.Record.Key)
		assert.Equal(t, "topic1", msg.Topic.Name)
		assert.Len(t, msg.Records, 10)
		assert.Equal(t, 9, msg.Index)

		m.Update(tests.Key(tea.KeyF3))
		m.Update(tests.Key(tea.KeyLeft))
		m.Update(tests.Key(tea.KeyEnter))
		m.Update(tests.Key(tea.KeyEnter))
		m.Update(tests.Key(tea.KeyF3))

		cmd = m.Update(tests.Key(tea.KeyEnter))

		msgs = tests.ExecuteBatchCmd(cmd)
		assert.Len(t, msgs, 1)
		assert.IsType(t, tabs.ToRecordDetailsPageCalledMsg{}, msgs[0])
		msg = msgs[0].(tabs.ToRecordDetailsPageCalledMsg).Details
		assert.Equal(t, "key-9", msg.Record.Key)
		assert.Equal(t, "topic1", msg.Topic.Name)
		assert.Len(t, msg.Records, 10)
		assert.Equal(t, 9, msg.Index)
	})

	t.Run("/ searches the topic for a key or value", func(t *testing.T) {
		reader := &recordingReader{}
		topic := &kadmin.ListedTopic{Name: "topic1", PartitionCount: 2}
		m, cmd := New(testConfig(), reader, nil, kadmin.NewDefaultReadDetails(topic), topic, false, tabs.NewMockTopicsTabNavigator())
		cmd()

		m.Update(kadmin.ConsumerRecordReceived{Records: []kadmin.ConsumerRecord{{Key: "key-1"}}})
		m.View(tests.NewKontext(), tests.Renderer)

		m.Update(tests.Key('/'))
		render := ansi.Strip(m.View(tests.NewKontext(), tests.Renderer))
		assert.Contains(t, render, "Key or Value")
		assert.Contains(t, render, "ctrl+f more options")
		assert.NotContains(t, render, "Partitions")

		tests.UpdateKeys(m, "order")
		submitted := m.Update(tests.Key(tea.KeyEnter))()
		m.Update(submitted)()

		assert.Len(t, reader.details, 2)
		assert.Equal(t, &kadmin.Filter{Term: "order"}, reader.details[1].Filter)
		assert.Equal(t, []int{0, 1}, reader.details[1].PartitionToRead)
		assert.Equal(t, kadmin.MostRecent, reader.details[1].StartPoint)

		render = ansi.Strip(m.View(tests.NewKontext(), tests.Renderer))
		assert.Contains(t, render, "Records:  0", "previous records are cleared")
		assert.NotContains(t, render, "Key or Value", "modal is closed")
	})

	t.Run("ctrl+f opens the expanded search and esc closes it", func(t *testing.T) {
		topic := &kadmin.ListedTopic{Name: "topic1", PartitionCount: 2}
		m, _ := New(testConfig(), &recordingReader{}, nil, kadmin.NewDefaultReadDetails(topic), topic, false, tabs.NewMockTopicsTabNavigator())

		m.Update(tests.Ctrl('f'))
		render := ansi.Strip(m.View(tests.NewKontext(), tests.Renderer))
		for _, tab := range []string{"Key or Value", "Key", "Value", "Start", "Partitions", "Limit"} {
			assert.Contains(t, render, tab)
		}
		assert.Contains(t, render, "ctrl+f fewer options")

		msg := m.Update(tests.Key(tea.KeyEsc))()
		assert.Nil(t, m.Update(msg), "stays on the records page")
		assert.NotContains(t, ansi.Strip(m.View(tests.NewKontext(), tests.Renderer)), "Partitions")
	})

	t.Run("OpenSearch waits for the search before reading", func(t *testing.T) {
		reader := &recordingReader{}
		topic := &kadmin.ListedTopic{Name: "topic1", PartitionCount: 1}
		m, cmd := New(testConfig(), reader, nil, kadmin.NewDefaultReadDetails(topic), topic, true, tabs.NewMockTopicsTabNavigator())

		assert.Nil(t, cmd)
		assert.Contains(t, ansi.Strip(m.View(tests.NewKontext(), tests.Renderer)), "Partitions")

		closed := m.Update(tests.Key(tea.KeyEsc))()
		assert.IsType(t, tabs.ToTopicsPageCalledMsg{}, m.Update(closed)())
		assert.Empty(t, reader.details)
	})

	t.Run("Select record with multiple keys on the same partition", func(t *testing.T) {
		m, _ := New(testConfig(),
			kadmin.NewMockKadmin(),
			nil,
			kadmin.ReadDetails{},
			&kadmin.ListedTopic{},
			false,
			tabs.NewMockTopicsTabNavigator(),
		)

		var records []kadmin.ConsumerRecord
		now := time.Date(2024, time.January, 1, 0, 0, 0, 0, time.UTC)
		for i := 0; i < 10; i++ {
			records = append(records, kadmin.ConsumerRecord{
				Key:       "X",
				Payload:   serdes.DesData{},
				Err:       nil,
				Partition: 0,
				Offset:    int64(i),
				Headers:   nil,
				Timestamp: now.Add(time.Duration(i) * time.Second),
			})
		}
		m.Update(kadmin.ConsumerRecordReceived{
			Records: records,
		})

		m.View(tests.NewKontext(), tests.Renderer)

		kb := tests.NewKeyboard(m)
		kb.Down()
		kb.Down()
		kb.Down()
		m.View(tests.NewKontext(), tests.Renderer)
		cmd := kb.EnterAndGetCmd()

		msg := cmd()
		assert.IsType(t, tabs.ToRecordDetailsPageCalledMsg{}, msg)
		record := (msg.(tabs.ToRecordDetailsPageCalledMsg)).Details.Record
		assert.EqualValues(t, 0, record.Partition)
		assert.EqualValues(t, 6, record.Offset)

	})

}

type recordingReader struct {
	details []kadmin.ReadDetails
}

func (r *recordingReader) ReadRecords(_ context.Context, rd kadmin.ReadDetails) tea.Msg {
	r.details = append(r.details, rd)
	return nil
}

// testConfig shows the preview on the right, as by default.
func testConfig() *config.Config {
	cfg := &config.Config{}
	config.NewInMemoryConfigIO(cfg)
	return cfg
}
