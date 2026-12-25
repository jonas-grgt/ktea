package schema_details_page

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/sradmin"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/clipper"
	"github.com/jonas-grgt/ktea/ui/components/notifier"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"github.com/stretchr/testify/assert"
	"testing"
)

type MockSchemaLister struct{}

func (m *MockSchemaLister) ListVersions(string, []int) tea.Msg {
	return nil
}

type MockSchemaDeleter struct {
}

func (m *MockSchemaDeleter) DeleteSchema(string, int) tea.Msg {
	return sradmin.SchemaDeletionStartedMsg{}
}

func TestSchemaDetailsPage(t *testing.T) {

	t.Run("When schemas not loaded yet", func(t *testing.T) {

		page, _ := New(&MockSchemaLister{}, &MockSchemaDeleter{}, sradmin.Subject{}, clipper.NewMock(), tabs.NewMockSrTabNavigator())

		t.Run("viewport ignores msgs", func(t *testing.T) {
			assert.Nil(t, page.vp)
			assert.Nil(t, page.schemas)

			page.Update(tea.WindowSizeMsg{})

			assert.Nil(t, page.vp)
		})

		t.Run("Title returns empty string", func(t *testing.T) {
			assert.Nil(t, page.vp)
			assert.Nil(t, page.schemas)

			title := page.Title()

			assert.Empty(t, title)
		})
	})

	t.Run("Title contains subject and version", func(t *testing.T) {
		page, _ := New(&MockSchemaLister{}, &MockSchemaDeleter{}, sradmin.Subject{
			Name:     "subject-name",
			Versions: nil,
		}, clipper.NewMock(), tabs.NewMockSrTabNavigator())

		page.Update(sradmin.SchemasListed{
			Schemas: []sradmin.Schema{
				{
					Id:      "123",
					Value:   "{\"type\":\"string\"}",
					Version: 1,
					Err:     nil,
				},
			},
		})

		title := page.Title()

		assert.Equal(t, "Subjects / subject-name / Versions / 1", title)
	})

	t.Run("Loading indicator", func(t *testing.T) {
		page, _ := New(&MockSchemaLister{}, &MockSchemaDeleter{}, sradmin.Subject{}, clipper.NewMock(), tabs.NewMockSrTabNavigator())

		t.Run("visible when fetching schemas", func(t *testing.T) {
			page.Update(sradmin.SchemaListingStarted{})

			render := ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))

			assert.Contains(t, render, "Loading schema")
		})

		t.Run("hidden when schemas are fetched", func(t *testing.T) {
			page.Update(sradmin.SchemasListed{
				Schemas: []sradmin.Schema{
					{
						Id:      "123",
						Value:   "{\"type\":\"string\"}",
						Version: 1,
						Err:     nil,
					},
				},
			})

			render := ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))

			assert.NotContains(t, render, "Loading schema")
		})
	})

	t.Run("esc goes back to subjects list", func(t *testing.T) {
		page, _ := New(&MockSchemaLister{}, &MockSchemaDeleter{}, sradmin.Subject{}, clipper.NewMock(), tabs.NewMockSrTabNavigator())

		cmds := page.Update(tests.Key(tea.KeyEsc))

		msgs := tests.ExecuteBatchCmd(cmds)

		assert.Contains(t, msgs, tabs.ToSubjectsPageCalledMsg{Refresh: false})
	})

	t.Run("Render single schema formatted", func(t *testing.T) {
		page, _ := New(&MockSchemaLister{}, &MockSchemaDeleter{}, sradmin.Subject{}, clipper.NewMock(), tabs.NewMockSrTabNavigator())

		page.Update(sradmin.SchemasListed{
			Schemas: []sradmin.Schema{
				{
					Id:      "123",
					Value:   "{\"type\":\"string\"}",
					Version: 1,
					Err:     nil,
				},
			},
		})

		render := ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))

		assert.Regexp(t, "│\\W+\"type\": \"string\"\\W+│\n│ }", render)
	})

	t.Run("Multiple versions", func(t *testing.T) {
		page, _ := New(&MockSchemaLister{}, &MockSchemaDeleter{}, sradmin.Subject{}, clipper.NewMock(), tabs.NewMockSrTabNavigator())

		page.Update(sradmin.SchemasListed{
			Schemas: []sradmin.Schema{
				{
					Id:      "111",
					Value:   "{\"type\":\"string\"}",
					Version: 1,
					Err:     nil,
				},
				{
					Id:      "222",
					Value:   "{\"type\":\"string\"}",
					Version: 2,
					Err:     nil,
				},
				{
					Id:      "333",
					Value:   "{\"type\":\"string\"}",
					Version: 3,
					Err:     nil,
				},
			},
		})

		render := ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))

		assert.Regexp(t, "1\\W+2\\W+«3»", render)
	})

	t.Run("Renders version IDs", func(t *testing.T) {
		page, _ := New(&MockSchemaLister{}, &MockSchemaDeleter{}, sradmin.Subject{}, clipper.NewMock(), tabs.NewMockSrTabNavigator())

		page.Update(sradmin.SchemasListed{
			Schemas: []sradmin.Schema{
				{
					Id:      "111",
					Value:   "{\"type\":\"string\"}",
					Version: 1,
					Err:     nil,
				},
				{
					Id:      "222",
					Value:   "{\"type\":\"string\"}",
					Version: 2,
					Err:     nil,
				},
				{
					Id:      "333",
					Value:   "{\"type\":\"string\"}",
					Version: 3,
					Err:     nil,
				},
			},
		})

		render := ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))

		assert.Regexp(t, "ID\\W+: 333", render)

		page.Update(tests.Key(tea.KeyLeft))
		page.Update(tests.Key(tea.KeyLeft))
		page.Update(tests.Key(tea.KeyEnter))

		render = ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))

		assert.Regexp(t, "ID\\W+: 111", render)
	})

	t.Run("schema view is scrollable", func(t *testing.T) {
		page, _ := New(&MockSchemaLister{}, &MockSchemaDeleter{}, sradmin.Subject{}, clipper.NewMock(), tabs.NewMockSrTabNavigator())

		page.Update(sradmin.SchemasListed{
			Schemas: []sradmin.Schema{
				{
					Id:      "123",
					Value:   "{\n  \"type\": \"record\",\n  \"name\": \"UserProfile\",\n  \"namespace\": \"com.example.avro\",\n  \"fields\": [\n    {\n      \"name\": \"userId\",\n      \"type\": \"string\",\n      \"doc\": \"Unique identifier for the user\"\n    },\n    {\n      \"name\": \"firstName\",\n      \"type\": [\"null\", \"string\"],\n      \"default\": null,\n      \"doc\": \"The user's first name, optional\"\n    },\n    {\n      \"name\": \"lastName\",\n      \"type\": [\"null\", \"string\"],\n      \"default\": null,\n      \"doc\": \"The user's last name, optional\"\n    },\n    {\n      \"name\": \"email\",\n      \"type\": \"string\",\n      \"doc\": \"Email address of the user\"\n    },\n    {\n      \"name\": \"age\",\n      \"type\": [\"null\", \"int\"],\n      \"default\": null,\n      \"doc\": \"Age of the user, optional\"\n    },\n    {\n      \"name\": \"isActive\",\n      \"type\": \"boolean\",\n      \"doc\": \"Indicates if the user is active\"\n    },\n    {\n      \"name\": \"signupDate\",\n      \"type\": {\n        \"type\": \"long\",\n        \"logicalType\": \"timestamp-millis\"\n      },\n      \"doc\": \"Timestamp of when the user signed up\"\n    }\n  ],\n  \"doc\": \"Schema for storing user profile data\"\n}\n",
					Version: 1,
					Err:     nil,
				},
			},
		})

		render := ansi.Strip(page.View(&kontext.ProgramKtx{
			WindowWidth:     100,
			WindowHeight:    25,
			AvailableHeight: 8,
		}, tests.Renderer))

		assert.Regexp(t, "│ {\\W+│\n│\\W+\"type\": \"record\",", render)
		assert.NotContains(t, render, "userId")

		page.Update(tests.Key(tea.KeyDown))
		page.Update(tests.Key(tea.KeyDown))
		page.Update(tests.Key(tea.KeyDown))

		render = ansi.Strip(page.View(&kontext.ProgramKtx{
			WindowWidth:     100,
			WindowHeight:    30,
			AvailableHeight: 9,
		}, tests.Renderer))

		assert.NotRegexp(t, "│ {\\W+│\n│\\W+\"type\": \"record\",", render)
		assert.Contains(t, render, "userId")
	})

	t.Run("Delete schema", func(t *testing.T) {
		page, _ := New(&MockSchemaLister{}, &MockSchemaDeleter{}, sradmin.Subject{
			Name:          "test-subject",
			Versions:      []int{1, 2},
			Compatibility: "BACKWARDS",
		}, clipper.NewMock(), tabs.NewMockSrTabNavigator())

		page.Update(sradmin.SchemasListed{
			Schemas: []sradmin.Schema{
				{
					Id:      "111",
					Value:   "{\n  \"type\": \"record\",\n  \"name\": \"UserProfile\",\n  \"namespace\": \"com.example.avro\",\n  \"fields\": [\n    {\n      \"name\": \"userId\",\n      \"type\": \"string\",\n      \"doc\": \"Unique identifier for the user\"\n    },\n    {\n      \"name\": \"firstName\",\n      \"type\": [\"null\", \"string\"],\n      \"default\": null,\n      \"doc\": \"The user's first name, optional\"\n    },\n    {\n      \"name\": \"lastName\",\n      \"type\": [\"null\", \"string\"],\n      \"default\": null,\n      \"doc\": \"The user's last name, optional\"\n    },\n    {\n      \"name\": \"email\",\n      \"type\": \"string\",\n      \"doc\": \"Email address of the user\"\n    },\n    {\n      \"name\": \"age\",\n      \"type\": [\"null\", \"int\"],\n      \"default\": null,\n      \"doc\": \"Age of the user, optional\"\n    },\n    {\n      \"name\": \"isActive\",\n      \"type\": \"boolean\",\n      \"doc\": \"Indicates if the user is active\"\n    },\n    {\n      \"name\": \"signupDate\",\n      \"type\": {\n        \"type\": \"long\",\n        \"logicalType\": \"timestamp-millis\"\n      },\n      \"doc\": \"Timestamp of when the user signed up\"\n    }\n  ],\n  \"doc\": \"Schema for storing user profile data\"\n}\n",
					Version: 1,
					Err:     nil,
				},
				{
					Id:      "123",
					Value:   "{\n  \"type\": \"record\",\n  \"name\": \"UserProfile\",\n  \"namespace\": \"com.example.avro\",\n  \"fields\": [\n    {\n      \"name\": \"userId\",\n      \"type\": \"string\",\n      \"doc\": \"Unique identifier for the user\"\n    },\n    {\n      \"name\": \"firstName\",\n      \"type\": [\"null\", \"string\"],\n      \"default\": null,\n      \"doc\": \"The user's first name, optional\"\n    },\n    {\n      \"name\": \"lastName\",\n      \"type\": [\"null\", \"string\"],\n      \"default\": null,\n      \"doc\": \"The user's last name, optional\"\n    },\n    {\n      \"name\": \"email\",\n      \"type\": \"string\",\n      \"doc\": \"Email address of the user\"\n    },\n    {\n      \"name\": \"age\",\n      \"type\": [\"null\", \"int\"],\n      \"default\": null,\n      \"doc\": \"Age of the user, optional\"\n    },\n    {\n      \"name\": \"isActive\",\n      \"type\": \"boolean\",\n      \"doc\": \"Indicates if the user is active\"\n    },\n    {\n      \"name\": \"signupDate\",\n      \"type\": {\n        \"type\": \"long\",\n        \"logicalType\": \"timestamp-millis\"\n      },\n      \"doc\": \"Timestamp of when the user signed up\"\n    }\n  ],\n  \"doc\": \"Schema for storing user profile data\"\n}\n",
					Version: 2,
					Err:     nil,
				},
			},
		})
		page.View(tests.NewKontext(), tests.Renderer)

		t.Run("F2 triggers version delete", func(t *testing.T) {
			page.Update(tests.Key(tea.KeyDown))
			page.Update(tests.Key(tea.KeyF2))

			render := ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))

			assert.Regexp(t, "Delete version 2 of schema?\\W+Delete!\\W+Cancel.", render)
		})

		t.Run("esc cancels deletion", func(t *testing.T) {
			page.Update(tests.Key(tea.KeyEsc))

			render := ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))

			assert.NotRegexp(t, "Delete version 2 of schema?\\W+Delete!\\W+Cancel.", render)
			assert.Contains(t, render, "ID      : 123")
		})

		t.Run("selecting cancel cancels deletion", func(t *testing.T) {
			page.Update(tests.Key(tea.KeyDown))
			page.Update(tests.Key(tea.KeyF2))
			page.Update(tests.Key(tea.KeyEnter))

			render := ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))

			assert.NotRegexp(t, "Delete version 2 of schema?\\W+Delete!\\W+Cancel.", render)
			assert.Contains(t, render, "ID      : 123")
		})

		t.Run("effectively delete schema", func(t *testing.T) {
			page.Update(tests.Key(tea.KeyF2))
			page.Update(tests.Key('d'))
			cmd := page.Update(tests.Key(tea.KeyEnter))

			assert.IsType(t, sradmin.SchemaDeletionStartedMsg{}, cmd())
		})

		t.Run("removes delete schema from list view", func(t *testing.T) {
			cmd := page.Update(sradmin.SchemaDeletedMsg{
				Version: 1,
			})

			render := ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))

			assert.Contains(t, render, "Versions:  «2»                                                                                     \n")
			assert.IsType(t, notifier.HideNotificationMsg{}, cmd())
			assert.Len(t, page.schemas, 1)
			assert.Contains(t, page.schemas, sradmin.Schema{
				Id:      "123",
				Value:   "{\n  \"type\": \"record\",\n  \"name\": \"UserProfile\",\n  \"namespace\": \"com.example.avro\",\n  \"fields\": [\n    {\n      \"name\": \"userId\",\n      \"type\": \"string\",\n      \"doc\": \"Unique identifier for the user\"\n    },\n    {\n      \"name\": \"firstName\",\n      \"type\": [\"null\", \"string\"],\n      \"default\": null,\n      \"doc\": \"The user's first name, optional\"\n    },\n    {\n      \"name\": \"lastName\",\n      \"type\": [\"null\", \"string\"],\n      \"default\": null,\n      \"doc\": \"The user's last name, optional\"\n    },\n    {\n      \"name\": \"email\",\n      \"type\": \"string\",\n      \"doc\": \"Email address of the user\"\n    },\n    {\n      \"name\": \"age\",\n      \"type\": [\"null\", \"int\"],\n      \"default\": null,\n      \"doc\": \"Age of the user, optional\"\n    },\n    {\n      \"name\": \"isActive\",\n      \"type\": \"boolean\",\n      \"doc\": \"Indicates if the user is active\"\n    },\n    {\n      \"name\": \"signupDate\",\n      \"type\": {\n        \"type\": \"long\",\n        \"logicalType\": \"timestamp-millis\"\n      },\n      \"doc\": \"Timestamp of when the user signed up\"\n    }\n  ],\n  \"doc\": \"Schema for storing user profile data\"\n}\n",
				Version: 2,
				Err:     nil,
			})
			assert.True(t, page.atLeastOneSchemaDeleted)
		})

		t.Run("removing last version of subject goes back to subjects page", func(t *testing.T) {
			cmd := page.Update(sradmin.SchemaDeletedMsg{
				Version: 2,
			})

			msgs := tests.ExecuteBatchCmd(cmd)
			assert.Contains(t, msgs, allSchemasDeletedMsg{}, msgs)

			assert.Equal(t, tabs.ToSubjectsPageCalledMsg{Refresh: true}, page.Update(allSchemasDeletedMsg{})())
		})
	})

	t.Run("Copy schema", func(t *testing.T) {
		var clippedText string
		clipMock := clipper.NewMock()
		clipMock.WriteFunc = func(text string) error {
			clippedText = text
			return nil
		}
		page, _ := New(&MockSchemaLister{}, &MockSchemaDeleter{}, sradmin.Subject{
			Name:          "test-subject",
			Versions:      []int{1, 2},
			Compatibility: "BACKWARDS",
		}, clipMock, tabs.NewMockSrTabNavigator())

		page.Update(sradmin.SchemasListed{
			Schemas: []sradmin.Schema{
				{
					Id:      "111",
					Value:   "{\n  \"type\": \"record\",\n  \"name\": \"UserProfile\",\n  \"namespace\": \"com.example.avro\",\n  \"fields\": [\n    {\n      \"name\": \"userId\",\n      \"type\": \"string\",\n      \"doc\": \"Unique identifier for the user\"\n    },\n    {\n      \"name\": \"firstName\",\n      \"type\": [\"null\", \"string\"],\n      \"default\": null,\n      \"doc\": \"The user's first name, optional\"\n    },\n    {\n      \"name\": \"lastName\",\n      \"type\": [\"null\", \"string\"],\n      \"default\": null,\n      \"doc\": \"The user's last name, optional\"\n    },\n    {\n      \"name\": \"email\",\n      \"type\": \"string\",\n      \"doc\": \"Email address of the user\"\n    },\n    {\n      \"name\": \"age\",\n      \"type\": [\"null\", \"int\"],\n      \"default\": null,\n      \"doc\": \"Age of the user, optional\"\n    },\n    {\n      \"name\": \"isActive\",\n      \"type\": \"boolean\",\n      \"doc\": \"Indicates if the user is active\"\n    },\n    {\n      \"name\": \"signupDate\",\n      \"type\": {\n        \"type\": \"long\",\n        \"logicalType\": \"timestamp-millis\"\n      },\n      \"doc\": \"Timestamp of when the user signed up\"\n    }\n  ],\n  \"doc\": \"Schema for storing user profile data\"\n}\n",
					Version: 1,
					Err:     nil,
				},
				{
					Id:      "123",
					Value:   "{\n  \"type\": \"record\",\n  \"name\": \"UserProfile2\",\n  \"namespace\": \"com.example.avro\",\n  \"fields\": [\n    {\n      \"name\": \"userId\",\n      \"type\": \"string\",\n      \"doc\": \"Unique identifier for the user\"\n    },\n    {\n      \"name\": \"firstName\",\n      \"type\": [\"null\", \"string\"],\n      \"default\": null,\n      \"doc\": \"The user's first name, optional\"\n    },\n    {\n      \"name\": \"lastName\",\n      \"type\": [\"null\", \"string\"],\n      \"default\": null,\n      \"doc\": \"The user's last name, optional\"\n    },\n    {\n      \"name\": \"email\",\n      \"type\": \"string\",\n      \"doc\": \"Email address of the user\"\n    },\n    {\n      \"name\": \"age\",\n      \"type\": [\"null\", \"int\"],\n      \"default\": null,\n      \"doc\": \"Age of the user, optional\"\n    },\n    {\n      \"name\": \"isActive\",\n      \"type\": \"boolean\",\n      \"doc\": \"Indicates if the user is active\"\n    },\n    {\n      \"name\": \"signupDate\",\n      \"type\": {\n        \"type\": \"long\",\n        \"logicalType\": \"timestamp-millis\"\n      },\n      \"doc\": \"Timestamp of when the user signed up\"\n    }\n  ],\n  \"doc\": \"Schema for storing user profile data\"\n}\n",
					Version: 2,
					Err:     nil,
				},
			},
		})

		cmds := page.Update(tests.Key('c'))

		for _, msg := range tests.ExecuteBatchCmd(cmds) {
			page.Update(msg)
		}

		render := ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))

		assert.Equal(t, "{\n  \"type\": \"record\",\n  \"name\": \"UserProfile2\",\n  \"namespace\": \"com.example.avro\",\n  \"fields\": [\n    {\n      \"name\": \"userId\",\n      \"type\": \"string\",\n      \"doc\": \"Unique identifier for the user\"\n    },\n    {\n      \"name\": \"firstName\",\n      \"type\": [\"null\", \"string\"],\n      \"default\": null,\n      \"doc\": \"The user's first name, optional\"\n    },\n    {\n      \"name\": \"lastName\",\n      \"type\": [\"null\", \"string\"],\n      \"default\": null,\n      \"doc\": \"The user's last name, optional\"\n    },\n    {\n      \"name\": \"email\",\n      \"type\": \"string\",\n      \"doc\": \"Email address of the user\"\n    },\n    {\n      \"name\": \"age\",\n      \"type\": [\"null\", \"int\"],\n      \"default\": null,\n      \"doc\": \"Age of the user, optional\"\n    },\n    {\n      \"name\": \"isActive\",\n      \"type\": \"boolean\",\n      \"doc\": \"Indicates if the user is active\"\n    },\n    {\n      \"name\": \"signupDate\",\n      \"type\": {\n        \"type\": \"long\",\n        \"logicalType\": \"timestamp-millis\"\n      },\n      \"doc\": \"Timestamp of when the user signed up\"\n    }\n  ],\n  \"doc\": \"Schema for storing user profile data\"\n}\n", clippedText)
		assert.Contains(t, render, "Schema copied")

	})
}

func TestEvolveFromSchemaDetailsPage(t *testing.T) {
	listed := func(schemas ...sradmin.Schema) *Model {
		page, _ := New(&MockSchemaLister{}, &MockSchemaDeleter{}, sradmin.Subject{
			Name: "orders-value", Versions: []int{1, 2}, Compatibility: "BACKWARD",
		}, clipper.NewMock(), tabs.NewMockSrTabNavigator())
		page.Update(sradmin.SchemasListed{Schemas: schemas})
		page.View(tests.NewKontext(), tests.Renderer)
		return page
	}

	t.Run("e opens the evolve page with the latest version", func(t *testing.T) {
		page := listed(
			sradmin.Schema{Id: "2", Value: `{"type":"int"}`, Version: 2, Type: "AVRO"},
			sradmin.Schema{Id: "1", Value: `{"type":"string"}`, Version: 1, Type: "AVRO"},
		)
		// an older version is selected
		page.Update(tests.Key(tea.KeyLeft))
		page.Update(tests.Key(tea.KeyEnter))

		msgs := tests.ExecuteBatchCmd(page.Update(tests.Key('e')))

		assert.Equal(t, []tea.Msg{tabs.ToEvolveSchemaPageCalledMsg{Details: tabs.EvolveSchemaPageDetails{
			Subject: sradmin.Subject{Name: "orders-value", Versions: []int{1, 2}, Compatibility: "BACKWARD"},
			Schema:  "{\n  \"type\": \"int\"\n}\n",
			Type:    "AVRO",
		}}}, msgs)
	})

	t.Run("e does nothing as long as the schemas are not loaded", func(t *testing.T) {
		page, _ := New(&MockSchemaLister{}, &MockSchemaDeleter{}, sradmin.Subject{Name: "orders-value"}, clipper.NewMock(), tabs.NewMockSrTabNavigator())
		page.View(tests.NewKontext(), tests.Renderer)

		assert.Empty(t, tests.ExecuteBatchCmd(page.Update(tests.Key('e'))))
	})

	t.Run("e does nothing when the latest version could not be fetched", func(t *testing.T) {
		page := listed(sradmin.Schema{Version: 2, Err: assert.AnError})

		assert.Empty(t, tests.ExecuteBatchCmd(page.Update(tests.Key('e'))))
	})

	t.Run("evolve is a shortcut", func(t *testing.T) {
		page := listed(sradmin.Schema{Id: "1", Value: `{"type":"string"}`, Version: 1})

		var names []string
		for _, s := range page.Shortcuts() {
			names = append(names, s.Name+" "+s.Keybinding)
		}

		assert.Contains(t, names, "Evolve e")
	})
}
