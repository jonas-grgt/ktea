package record_details_page

import (
	"fmt"
	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/serdes"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/clipper"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
)

func TestRecordDetailsPage(t *testing.T) {
	t.Run("c copies the selected header value while the headers are focused", func(t *testing.T) {
		long := "a long header value with many words that does not fit " + strings.Repeat("abcdefghij", 8)
		record := &kadmin.ConsumerRecord{
			Payload: serdes.DesData{Value: "{}"},
			Headers: []kadmin.Header{
				{Key: "a", Value: kadmin.NewHeaderValue("first")},
				{Key: "trace", Value: kadmin.NewHeaderValue(long)},
			},
		}
		var copied string
		clip := &clipper.MockClipper{WriteFunc: func(text string) error {
			copied = text
			return nil
		}}
		ktx := tests.NewKontext(tests.WithWindowWidth(120))
		m := New(record, nil, []kadmin.ConsumerRecord{*record}, 0, clip, ktx, tabs.NewMockTopicsTabNavigator())
		m.View(ktx, tests.Renderer)

		m.Update(tests.Key('h'))
		m.Update(tests.Key(tea.KeyDown))
		assert.Contains(t, m.Shortcuts(), statusbar.Shortcut{Name: "Copy Header Value", Keybinding: "c"})
		msgs := tests.ExecuteBatchCmd(m.Update(tests.Key('c')))

		assert.Equal(t, long, copied, "the complete value, not wrapped")
		assert.Contains(t, msgs, HeaderValueCopiedMsg{})
	})

	t.Run("wraps long header values", func(t *testing.T) {
		token := strings.Repeat("abcdefghij", 8)
		record := &kadmin.ConsumerRecord{
			Payload: serdes.DesData{Value: "{}"},
			Headers: []kadmin.Header{
				{Key: "trace", Value: kadmin.NewHeaderValue("a long header value with many words that does not fit " + token)},
			},
		}
		ktx := tests.NewKontext(tests.WithWindowWidth(120))
		m := New(record, nil, []kadmin.ConsumerRecord{*record}, 0, clipper.NewMock(), ktx, tabs.NewMockTopicsTabNavigator())

		render := ansi.Strip(m.View(ktx, tests.Renderer))

		// the value is split across lines, but complete
		assert.NotContains(t, render, token)
		joined := strings.NewReplacer("│", "", " ", "", "\n", "").Replace(render)
		assert.Contains(t, joined, "alongheadervaluewithmanywordsthatdoesnotfit"+token)
	})

	t.Run("c-h or arrows toggles focus between content and headers", func(t *testing.T) {
		record := &kadmin.ConsumerRecord{
			Key:       "",
			Payload:   serdes.DesData{Value: ""},
			Partition: 0,
			Offset:    0,
			Headers: []kadmin.Header{
				{
					Key:   "h1",
					Value: kadmin.NewHeaderValue("v2"),
				},
			},
		}
		m := New(record,
			nil,
			[]kadmin.ConsumerRecord{*record},
			0,
			clipper.NewMock(),
			tests.NewKontext(),
			tabs.NewMockTopicsTabNavigator(),
		)
		// init ui
		m.View(tests.Kontext, tests.Renderer)

		assert.Equal(t, mainViewFocus, m.focus)

		m.Update(tests.Key(tea.KeyLeft))

		assert.Equal(t, headersViewFocus, m.focus)

		m.Update(tests.Key(tea.KeyRight))

		assert.Equal(t, mainViewFocus, m.focus)

		m.Update(tests.Key(tea.KeyRight))

		assert.Equal(t, headersViewFocus, m.focus)

		m.Update(tests.Key(tea.KeyLeft))

		assert.Equal(t, mainViewFocus, m.focus)
	})

	t.Run("view schema", func(t *testing.T) {
		t.Run("Shortcut not visible when cluster has no SchemaRegistry", func(t *testing.T) {
			ktx := *tests.NewKontext(tests.WithConfig(&config.Config{
				Clusters: []config.Cluster{
					{
						Name:             "",
						Color:            "",
						Active:           true,
						BootstrapServers: nil,
						SASLConfig: config.SASLConfig{
							AuthMethod: config.AuthMethodNone,
						},
						SchemaRegistry: nil,
						TLSConfig:      config.TLSConfig{Enable: false},
					},
				},
				ConfigIO: nil,
			}))
			record := &kadmin.ConsumerRecord{
				Key:       "",
				Payload:   serdes.DesData{Value: ""},
				Partition: 0,
				Offset:    0,
				Headers: []kadmin.Header{
					{
						Key:   "h1",
						Value: kadmin.NewHeaderValue("v2"),
					},
				},
			}
			m := New(record,
				nil,
				[]kadmin.ConsumerRecord{*record},
				0,
				clipper.NewMock(),
				&ktx,
				tabs.NewMockTopicsTabNavigator(),
			)

			shortcuts := m.Shortcuts()

			assert.NotContains(t, shortcuts, statusbar.Shortcut{
				Name:       "View Schema",
				Keybinding: "C-s",
			})
		})

		t.Run("Shortcut visible when cluster has SchemaRegistry", func(t *testing.T) {
			ktx := *tests.NewKontext(tests.WithConfig(&config.Config{
				Clusters: []config.Cluster{
					{
						Name:             "",
						Color:            "",
						Active:           true,
						BootstrapServers: nil,
						SASLConfig: config.SASLConfig{
							AuthMethod: config.AuthMethodNone,
						},
						SchemaRegistry: &config.SchemaRegistryConfig{
							Url:      "http://localhost:8080",
							Username: "john",
							Password: "doe",
						},
						TLSConfig: config.TLSConfig{Enable: false},
					},
				},
				ConfigIO: nil,
			}))
			record := &kadmin.ConsumerRecord{
				Key:       "",
				Payload:   serdes.DesData{Value: ""},
				Partition: 0,
				Offset:    0,
				Headers: []kadmin.Header{
					{
						Key:   "h1",
						Value: kadmin.NewHeaderValue("v2"),
					},
				},
			}
			m := New(record,
				nil,
				[]kadmin.ConsumerRecord{*record},
				0,
				clipper.NewMock(),
				&ktx,
				tabs.NewMockTopicsTabNavigator(),
			)

			shortcuts := m.Shortcuts()

			assert.Contains(t, shortcuts, statusbar.Shortcut{
				Name:       "Toggle Record/Schema",
				Keybinding: "tab",
			})
		})

		t.Run("Shortcut leads to Schema", func(t *testing.T) {
			ktx := *tests.NewKontext(tests.WithConfig(&config.Config{
				Clusters: []config.Cluster{
					{
						Name:             "",
						Color:            "",
						Active:           true,
						BootstrapServers: nil,
						SASLConfig: config.SASLConfig{
							AuthMethod: config.AuthMethodNone,
						},
						SchemaRegistry: &config.SchemaRegistryConfig{
							Url:      "http://localhost:8080",
							Username: "john",
							Password: "doe",
						},
						TLSConfig: config.TLSConfig{Enable: false},
					},
				},
				ConfigIO: nil,
			}))
			record := &kadmin.ConsumerRecord{
				Key: "",
				Payload: serdes.DesData{Value: `{"Name": "john", "Age": 12"}`, Schema: `
{
   "type" : "record",
   "namespace" : "ktea.test",
   "name" : "Person",
   "fields" : [
      { "name" : "Name" , "type" : "string" },
      { "name" : "Age" , "type" : "int" }
   ]
}
`},
				Partition: 0,
				Offset:    0,
				Headers: []kadmin.Header{
					{
						Key:   "h1",
						Value: kadmin.NewHeaderValue("v2"),
					},
				},
			}
			m := New(record,
				nil,
				[]kadmin.ConsumerRecord{*record},
				0,
				clipper.NewMock(),
				&ktx,
				tabs.NewMockTopicsTabNavigator(),
			)

			m.View(tests.NewKontext(), tests.Renderer)
			m.Update(tests.Key(tea.KeyTab))

			render := ansi.Strip(m.View(tests.NewKontext(), tests.Renderer))

			assert.Contains(t, render, `"namespace": "ktea.test"`)
		})
	})

	t.Run("Display record without headers", func(t *testing.T) {
		record := &kadmin.ConsumerRecord{
			Key:       "",
			Payload:   serdes.DesData{Value: ""},
			Partition: 0,
			Offset:    0,
			Headers:   nil,
		}
		m := New(record,
			nil,
			[]kadmin.ConsumerRecord{*record},
			0,
			clipper.NewMock(),
			tests.NewKontext(),
			tabs.NewMockTopicsTabNavigator(),
		)

		render := ansi.Strip(m.View(tests.NewKontext(), tests.Renderer))

		assert.Contains(t, render, "No headers present")
	})

	t.Run("Title contains topic name, partition and offset", func(t *testing.T) {
		record := &kadmin.ConsumerRecord{
			Key:       "ABC",
			Payload:   serdes.DesData{Value: ""},
			Partition: 88,
			Offset:    123,
			Headers:   nil,
		}
		m := New(record,
			&kadmin.ListedTopic{Name: "dev.title.test"},
			[]kadmin.ConsumerRecord{*record},
			0,
			clipper.NewMock(),
			tests.NewKontext(),
			tabs.NewMockTopicsTabNavigator(),
		)

		title := m.Title()

		assert.Equal(t, title, "Topics / dev.title.test / Partition / 88 / Offset / 123")
	})

	t.Run("Copy payload", func(t *testing.T) {
		var clippedText string
		clipMock := clipper.NewMock()
		clipMock.WriteFunc = func(text string) error {
			clippedText = text
			return nil
		}
		record := &kadmin.ConsumerRecord{
			Key:       "740ed9fd-195f-427e-8e0d-adb63d9c16ed",
			Payload:   serdes.DesData{Value: `{"name":"John"}`},
			Partition: 0,
			Offset:    123,
			Headers: []kadmin.Header{
				{
					Key:   "h1",
					Value: kadmin.NewHeaderValue("v1"),
				},
			},
		}
		m := New(record,
			nil,
			[]kadmin.ConsumerRecord{*record},
			0,
			clipMock,
			tests.NewKontext(),
			tabs.NewMockTopicsTabNavigator(),
		)

		m.View(tests.NewKontext(), tests.Renderer)

		cmds := m.Update(tests.Key('c'))
		for _, msg := range tests.ExecuteBatchCmd(cmds) {
			m.Update(msg)
		}

		render := ansi.Strip(m.View(tests.NewKontext(), tests.Renderer))

		assert.Equal(t, "{\n\t\"name\": \"John\"\n}", clippedText)
		assert.Contains(t, render, "Payload copied")
	})

	t.Run("Copy schema", func(t *testing.T) {
		var clippedText string
		clipMock := clipper.NewMock()
		clipMock.WriteFunc = func(text string) error {
			clippedText = text
			return nil
		}
		record := &kadmin.ConsumerRecord{
			Key: "740ed9fd-195f-427e-8e0d-adb63d9c16ed",
			Payload: serdes.DesData{Value: `{"name":"John"}`, Schema: `
{
  "type"": "record",
  "name": "Person",
  "namespace": "io.jonasg.ktea",
  "fields": [ {"name": "name", "type": "string"} ]
}`},
			Partition: 0,
			Offset:    123,
			Headers: []kadmin.Header{
				{
					Key:   "h1",
					Value: kadmin.NewHeaderValue("v1"),
				},
			},
		}
		m := New(record,
			nil,
			[]kadmin.ConsumerRecord{*record},
			0,
			clipMock,
			tests.NewKontext(),
			tabs.NewMockTopicsTabNavigator(),
		)

		m.View(tests.NewKontext(), tests.Renderer)

		cmds := m.Update(tests.Key(tea.KeyTab))
		cmds = m.Update(tests.Key('c'))
		for _, msg := range tests.ExecuteBatchCmd(cmds) {
			m.Update(msg)
		}

		render := ansi.Strip(m.View(tests.NewKontext(), tests.Renderer))

		tests.TrimAndEqual(t, clippedText, `
{
  "type"": "record",
  "name": "Person",
  "namespace": "io.jonasg.ktea",
  "fields": [ {"name": "name", "type": "string"} ]
}`)
		assert.Contains(t, render, "Schema copied")
	})

	t.Run("Copy header value", func(t *testing.T) {
		var clippedText string
		clipMock := clipper.NewMock()
		clipMock.WriteFunc = func(text string) error {
			clippedText = text
			return nil
		}
		record := &kadmin.ConsumerRecord{
			Key:       "740ed9fd-195f-427e-8e0d-adb63d9c16ed",
			Payload:   serdes.DesData{Value: `{"name":"John"}`},
			Partition: 0,
			Offset:    123,
			Headers: []kadmin.Header{
				{
					Key:   "h1",
					Value: kadmin.NewHeaderValue("v1"),
				},
				{
					Key:   "h2",
					Value: kadmin.NewHeaderValue("v2"),
				},
				{
					Key:   "h3",
					Value: kadmin.NewHeaderValue("v3\nv3"),
				},
			},
		}
		m := New(record,
			nil,
			[]kadmin.ConsumerRecord{*record},
			0,
			clipMock,
			tests.NewKontext(),
			tabs.NewMockTopicsTabNavigator(),
		)

		m.View(tests.NewKontext(), tests.Renderer)

		m.Update(tests.Key(tea.KeyLeft))
		m.Update(tests.Key(tea.KeyDown))
		m.Update(tests.Key(tea.KeyDown))

		cmds := m.Update(tests.Key('c'))
		for _, msg := range tests.ExecuteBatchCmd(cmds) {
			m.Update(msg)
		}

		render := ansi.Strip(m.View(tests.NewKontext(), tests.Renderer))

		assert.Equal(t, "v3\nv3", clippedText)
		assert.Contains(t, render, "Header Value copied")
	})

	t.Run("Copy header value failed", func(t *testing.T) {
		clipMock := clipper.NewMock()
		clipMock.WriteFunc = func(text string) error {
			return fmt.Errorf("unable to access clipboard")
		}
		record := &kadmin.ConsumerRecord{
			Key:       "740ed9fd-195f-427e-8e0d-adb63d9c16ed",
			Payload:   serdes.DesData{Value: `{"name":"John"}`},
			Partition: 0,
			Offset:    123,
			Headers: []kadmin.Header{
				{
					Key:   "h1",
					Value: kadmin.NewHeaderValue("v1"),
				},
				{
					Key:   "h2",
					Value: kadmin.NewHeaderValue("v2"),
				},
				{
					Key:   "h3",
					Value: kadmin.NewHeaderValue("v3\nv3"),
				},
			},
		}
		m := New(record,
			nil,
			[]kadmin.ConsumerRecord{*record},
			0,
			clipMock,
			tests.NewKontext(),
			tabs.NewMockTopicsTabNavigator(),
		)

		m.View(tests.NewKontext(), tests.Renderer)

		m.Update(tests.Key(tea.KeyLeft))
		m.Update(tests.Key(tea.KeyDown))
		m.Update(tests.Key(tea.KeyDown))

		cmds := m.Update(tests.Key('c'))
		for _, msg := range tests.ExecuteBatchCmd(cmds) {
			m.Update(msg)
		}

		render := ansi.Strip(m.View(tests.NewKontext(), tests.Renderer))

		assert.Contains(t, render, "Copy failed: unable to access clipboard")
	})

	t.Run("Copy payload failed", func(t *testing.T) {
		clipMock := clipper.NewMock()
		clipMock.WriteFunc = func(text string) error {
			return fmt.Errorf("unable to access clipboard")
		}
		record := &kadmin.ConsumerRecord{
			Key:       "740ed9fd-195f-427e-8e0d-adb63d9c16ed",
			Payload:   serdes.DesData{Value: `{"name":"John"}`},
			Partition: 0,
			Offset:    123,
			Headers: []kadmin.Header{
				{
					Key:   "h1",
					Value: kadmin.NewHeaderValue("v1"),
				},
			},
		}
		m := New(record,
			nil,
			[]kadmin.ConsumerRecord{*record},
			0,
			clipMock,
			tests.NewKontext(),
			tabs.NewMockTopicsTabNavigator(),
		)

		m.View(tests.NewKontext(), tests.Renderer)

		cmds := m.Update(tests.Key('c'))
		for _, msg := range tests.ExecuteBatchCmd(cmds) {
			m.Update(msg)
		}

		render := ansi.Strip(m.View(tests.NewKontext(), tests.Renderer))

		assert.Contains(t, render, "Copy failed: unable to access clipboard")
	})

	t.Run("on deserialization error", func(t *testing.T) {
		record := &kadmin.ConsumerRecord{
			Key:       "",
			Payload:   serdes.DesData{Value: ""},
			Err:       fmt.Errorf("deserialization error"),
			Partition: 0,
			Offset:    0,
			Headers:   []kadmin.Header{},
		}
		m := New(record,
			nil,
			[]kadmin.ConsumerRecord{*record},
			0,
			clipper.NewMock(),
			tests.NewKontext(),
			tabs.NewMockTopicsTabNavigator(),
		)

		// init ui
		render := ansi.Strip(m.View(tests.NewKontext(), tests.Renderer))

		assert.Contains(t, render, "deserialization error")
		assert.Contains(t, render, "Unable to render payload")

		t.Run("do not update viewport", func(t *testing.T) {
			// do not crash but ignore the update
			m.Update(tests.Key(tea.KeyF2))
		})
	})
}

func TestRecordNavigation(t *testing.T) {
	nKey := tests.Key('n')
	pKey := tests.Key('p')

	t.Run("n navigates to next record", func(t *testing.T) {
		record1 := &kadmin.ConsumerRecord{
			Key:       "key-0",
			Payload:   serdes.DesData{Value: `{"value":"first"}`},
			Partition: 0,
			Offset:    0,
		}
		record2 := &kadmin.ConsumerRecord{
			Key:       "key-1",
			Payload:   serdes.DesData{Value: `{"value":"second"}`},
			Partition: 0,
			Offset:    1,
		}
		records := []kadmin.ConsumerRecord{*record1, *record2}

		m := New(record1,
			&kadmin.ListedTopic{Name: "topic1"},
			records,
			0,
			clipper.NewMock(),
			tests.NewKontext(),
			tabs.NewMockTopicsTabNavigator(),
		)
		m.View(tests.NewKontext(), tests.Renderer)

		cmds := m.Update(nKey)
		for _, msg := range tests.ExecuteBatchCmd(cmds) {
			m.Update(msg)
		}

		assert.Equal(t, 1, m.recordIndex)
		assert.Equal(t, "key-1", m.record.Key)
	})

	t.Run("n shows error when no more records", func(t *testing.T) {
		record := &kadmin.ConsumerRecord{
			Key:       "key-0",
			Payload:   serdes.DesData{Value: `{"value":"first"}`},
			Partition: 0,
			Offset:    0,
		}
		records := []kadmin.ConsumerRecord{*record}

		m := New(record,
			&kadmin.ListedTopic{Name: "topic1"},
			records,
			0,
			clipper.NewMock(),
			tests.NewKontext(),
			tabs.NewMockTopicsTabNavigator(),
		)
		m.View(tests.NewKontext(), tests.Renderer)

		cmds := m.Update(nKey)

		render := ansi.Strip(m.View(tests.NewKontext(), tests.Renderer))
		assert.Contains(t, render, "no more records")
		assert.Empty(t, cmds)
	})

	t.Run("p navigates to previous record", func(t *testing.T) {
		record1 := &kadmin.ConsumerRecord{
			Key:       "key-0",
			Payload:   serdes.DesData{Value: `{"value":"first"}`},
			Partition: 0,
			Offset:    0,
		}
		record2 := &kadmin.ConsumerRecord{
			Key:       "key-1",
			Payload:   serdes.DesData{Value: `{"value":"second"}`},
			Partition: 0,
			Offset:    1,
		}
		records := []kadmin.ConsumerRecord{*record1, *record2}

		m := New(record2,
			&kadmin.ListedTopic{Name: "topic1"},
			records,
			1,
			clipper.NewMock(),
			tests.NewKontext(),
			tabs.NewMockTopicsTabNavigator(),
		)
		m.View(tests.NewKontext(), tests.Renderer)

		cmds := m.Update(pKey)
		for _, msg := range tests.ExecuteBatchCmd(cmds) {
			m.Update(msg)
		}

		assert.Equal(t, 0, m.recordIndex)
		assert.Equal(t, "key-0", m.record.Key)
	})

	t.Run("p shows error when no previous records", func(t *testing.T) {
		record := &kadmin.ConsumerRecord{
			Key:       "key-0",
			Payload:   serdes.DesData{Value: `{"value":"first"}`},
			Partition: 0,
			Offset:    0,
		}
		records := []kadmin.ConsumerRecord{*record}

		m := New(record,
			&kadmin.ListedTopic{Name: "topic1"},
			records,
			0,
			clipper.NewMock(),
			tests.NewKontext(),
			tabs.NewMockTopicsTabNavigator(),
		)
		m.View(tests.NewKontext(), tests.Renderer)

		cmds := m.Update(pKey)

		render := ansi.Strip(m.View(tests.NewKontext(), tests.Renderer))
		assert.Contains(t, render, "no previous records")
		assert.Empty(t, cmds)
	})

	t.Run("Shortcuts show next/prev when multiple records", func(t *testing.T) {
		ktx := *tests.NewKontext(tests.WithConfig(&config.Config{
			Clusters: []config.Cluster{
				{
					Name:             "cluster1",
					Color:            "",
					Active:           true,
					BootstrapServers: nil,
					SASLConfig:       config.SASLConfig{AuthMethod: config.AuthMethodNone},
					SchemaRegistry:   nil,
					TLSConfig:        config.TLSConfig{Enable: false},
				},
			},
			ConfigIO: nil,
		}))
		record1 := &kadmin.ConsumerRecord{
			Key:       "key-0",
			Payload:   serdes.DesData{Value: `{"value":"first"}`},
			Partition: 0,
			Offset:    0,
		}
		record2 := &kadmin.ConsumerRecord{
			Key:       "key-1",
			Payload:   serdes.DesData{Value: `{"value":"second"}`},
			Partition: 0,
			Offset:    1,
		}
		records := []kadmin.ConsumerRecord{*record1, *record2}

		m := New(record1,
			&kadmin.ListedTopic{Name: "topic1"},
			records,
			0,
			clipper.NewMock(),
			&ktx,
			tabs.NewMockTopicsTabNavigator(),
		)

		shortcuts := m.Shortcuts()

		foundNext := false
		foundPrev := false
		for _, sc := range shortcuts {
			if sc.Name == "Next Record" {
				foundNext = true
			}
			if sc.Name == "Prev Record" {
				foundPrev = true
			}
		}
		assert.True(t, foundNext, "Next Record shortcut should be present")
		assert.True(t, foundPrev, "Prev Record shortcut should be present")
	})

	t.Run("Shortcuts hidden when single record", func(t *testing.T) {
		ktx := *tests.NewKontext(tests.WithConfig(&config.Config{
			Clusters: []config.Cluster{
				{
					Name:             "cluster1",
					Color:            "",
					Active:           true,
					BootstrapServers: nil,
					SASLConfig:       config.SASLConfig{AuthMethod: config.AuthMethodNone},
					SchemaRegistry:   nil,
					TLSConfig:        config.TLSConfig{Enable: false},
				},
			},
			ConfigIO: nil,
		}))
		record := &kadmin.ConsumerRecord{
			Key:       "key-0",
			Payload:   serdes.DesData{Value: `{"value":"first"}`},
			Partition: 0,
			Offset:    0,
		}
		records := []kadmin.ConsumerRecord{*record}

		m := New(record,
			&kadmin.ListedTopic{Name: "topic1"},
			records,
			0,
			clipper.NewMock(),
			&ktx,
			tabs.NewMockTopicsTabNavigator(),
		)

		shortcuts := m.Shortcuts()

		for _, sc := range shortcuts {
			assert.NotEqual(t, "Next Record", sc.Name)
			assert.NotEqual(t, "Prev Record", sc.Name)
		}
	})
}

func TestJumpToMatches(t *testing.T) {
	var fields []string
	for i := range 80 {
		fields = append(fields, fmt.Sprintf(`"f%d":"%s"`, i, map[bool]string{true: "FAILED", false: "ok"}[i == 10 || i == 50 || i == 70]))
	}
	record := &kadmin.ConsumerRecord{Payload: serdes.DesData{Value: "{" + strings.Join(fields, ",") + "}"}}
	ktx := tests.NewKontext(tests.WithWindowWidth(120))
	ktx.AvailableHeight = 20
	newPage := func(filter *kadmin.Filter) *Model {
		m := New(record, nil, []kadmin.ConsumerRecord{*record}, 0, clipper.NewMock(), ktx, tabs.NewMockTopicsTabNavigator())
		m.MarkMatches(filter)
		m.View(ktx, tests.Renderer)
		return m
	}
	search := &kadmin.Filter{ValueFilter: kadmin.ContainsFilterType, ValueSearchTerm: "FAILED"}
	visible := func(m *Model) string { return ansi.Strip(m.View(ktx, tests.Renderer)) }

	t.Run("m and M scroll to the matches and wrap around", func(t *testing.T) {
		m := newPage(search)
		assert.NotContains(t, visible(m), `"f50"`)
		assert.Contains(t, m.Shortcuts(), statusbar.Shortcut{Name: "Next/Prev Match", Keybinding: "m/M"})

		m.Update(tests.Key('m'))
		assert.Contains(t, visible(m), `"f10"`)
		assert.Contains(t, m.Shortcuts(), statusbar.Shortcut{Name: "Next/Prev Match (1/3)", Keybinding: "m/M"})

		m.Update(tests.Key('m'))
		assert.Contains(t, visible(m), `"f50"`)

		m.Update(tests.Key('M'))
		m.Update(tests.Key('M'))
		assert.Contains(t, visible(m), `"f70"`, "wrapped to the last match")
	})

	t.Run("without matches there is nothing to jump to", func(t *testing.T) {
		m := newPage(nil)

		m.Update(tests.Key('m'))

		assert.NotContains(t, m.Shortcuts(), statusbar.Shortcut{Name: "Next/Prev Match", Keybinding: "m/M"})
	})
}

func TestHeaderMatchesAreMarked(t *testing.T) {
	record := &kadmin.ConsumerRecord{
		Payload: serdes.DesData{Value: "{}"},
		Headers: []kadmin.Header{
			{Key: "other", Value: kadmin.NewHeaderValue("nothing")},
			{Key: "trace-id", Value: kadmin.NewHeaderValue("abc-trace-1")},
		},
	}
	ktx := tests.NewKontext(tests.WithWindowWidth(140))
	m := New(record, nil, []kadmin.ConsumerRecord{*record}, 0, clipper.NewMock(), ktx, tabs.NewMockTopicsTabNavigator())
	m.MarkMatches(&kadmin.Filter{HeaderFilter: kadmin.ContainsFilterType, HeaderSearchTerm: "trace"})

	marked := styles.Match.Render("trace")

	view := m.View(ktx, tests.Renderer)
	assert.Contains(t, view, marked+"-id", "the key of a header that is not selected")

	m.Update(tests.Key('h'))
	m.Update(tests.Key(tea.KeyDown))
	view = m.View(ktx, tests.Renderer)
	assert.Contains(t, view, "\x1b[4mtrace\x1b[24m-id", "the key of the selected header is underlined")
	assert.Contains(t, view, "abc-"+marked+"-1", "the value of the selected header")
}

func TestMatchShortcutComesBeforeTheRecordNavigation(t *testing.T) {
	record := &kadmin.ConsumerRecord{Payload: serdes.DesData{Value: `{"s":"FAILED"}`}}
	records := []kadmin.ConsumerRecord{*record, *record}
	ktx := tests.NewKontext(tests.WithWindowWidth(120))
	m := New(record, nil, records, 0, clipper.NewMock(), ktx, tabs.NewMockTopicsTabNavigator())
	m.MarkMatches(&kadmin.Filter{Term: "failed"})

	// the footer is built before the page is drawn, and drops the last shortcuts when it is too narrow
	var names []string
	for _, s := range m.Shortcuts() {
		names = append(names, s.Name)
	}
	assert.Less(t, slices.Index(names, "Next/Prev Match"), slices.Index(names, "Next Record"))
	assert.GreaterOrEqual(t, slices.Index(names, "Next/Prev Match"), 0)
}

func TestMetaInfoShowsSizeInBytes(t *testing.T) {
	record := &kadmin.ConsumerRecord{Key: "key", RawValue: make([]byte, 1_500)}

	assert.Contains(t, metaInfo(record, record.Key), "size: 1,503 bytes")
}
