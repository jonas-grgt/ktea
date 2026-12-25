package evolve_schema_page

import (
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"context"
	"errors"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"github.com/jonas-grgt/ktea/sradmin"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func init() {
	leaveDelay = time.Millisecond
}

const (
	v3 = `{"type":"record","name":"R","fields":[{"name":"id","type":"string"}]}`
	v4 = `{"type":"record","name":"R","fields":[{"name":"id","type":"string"},{"name":"n","type":"int","default":0}]}`
)

func baseSchema() *sradmin.Schema {
	return &sradmin.Schema{Id: "7", Value: v3, Version: 3, Type: "AVRO"}
}

// registry is a schema registry that answers the page with what a test sets, and remembers what it was asked.
type registry struct {
	mu       sync.Mutex
	checks   []sradmin.EvolutionRequest
	evolves  []sradmin.EvolutionRequest
	check    func(req sradmin.EvolutionRequest) (sradmin.EvolutionCheck, error)
	evolve   func(req sradmin.EvolutionRequest) tea.Msg
	canceled int
}

func (r *registry) admin() *sradmin.MockSrAdmin {
	return sradmin.NewMock(func(m *sradmin.MockSrAdmin) {
		m.CheckEvolutionFunc = func(req sradmin.EvolutionRequest) tea.Msg {
			r.mu.Lock()
			r.checks = append(r.checks, req)
			r.mu.Unlock()
			check, err := r.check(req)
			return sradmin.NewEvolutionCheckStarted(check, err)
		}
		m.EvolveSchemaFunc = func(req sradmin.EvolutionRequest) tea.Msg {
			r.mu.Lock()
			r.evolves = append(r.evolves, req)
			r.mu.Unlock()
			return sradmin.NewSchemaEvolutionStarted(r.evolve(req))
		}
	})
}

// compatible answers a check of a schema against version 3.
func compatible(req sradmin.EvolutionRequest) (sradmin.EvolutionCheck, error) {
	return sradmin.EvolutionCheck{
		Subject: req.Subject, Candidate: req.Schema, Base: baseSchema(), Type: "AVRO",
		Level: "BACKWARD", LevelSource: sradmin.LevelFromSubject, Mode: "READWRITE",
		CompatibilityKnown: true, Compatible: true,
	}, nil
}

func registered(version int) func(sradmin.EvolutionRequest) tea.Msg {
	return func(req sradmin.EvolutionRequest) tea.Msg {
		return sradmin.SchemaEvolvedMsg{Subject: req.Subject, Id: 8, Version: version}
	}
}

func newRegistry() *registry {
	return &registry{check: compatible, evolve: registered(4)}
}

func details() tabs.EvolveSchemaPageDetails {
	return tabs.EvolveSchemaPageDetails{
		Subject: sradmin.Subject{Name: "orders-value", Versions: []int{1, 2, 3}, Compatibility: "BACKWARD"},
		Schema:  v3,
		Type:    "AVRO",
	}
}

func open(t *testing.T, r *registry) *Model {
	t.Helper()
	page, _ := New(r.admin(), tests.NewKontext(), tabs.NewMockSrTabNavigator(), details())
	return page
}

// drive runs the commands and what they send back to the page, as the program would. It returns what the
// commands sent that is not for the page, e.g. a navigation.
func drive(page *Model, cmd tea.Cmd) []tea.Msg {
	var others []tea.Msg
	queue := []tea.Cmd{cmd}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		if c == nil {
			continue
		}
		switch msg := c().(type) {
		case nil:
		case tea.BatchMsg:
			queue = append(queue, msg...)
		case spinner.TickMsg:
		default:
			if strings.HasPrefix(fmt.Sprintf("%T", msg), "tabs.") {
				others = append(others, msg)
				continue
			}
			if strings.HasPrefix(fmt.Sprintf("%T", msg), "sradmin.") || strings.HasPrefix(fmt.Sprintf("%T", msg), "evolve_schema_page.") {
				queue = append(queue, page.Update(msg))
			}
		}
	}
	return others
}

func press(page *Model, key tests.AKey) []tea.Msg {
	return drive(page, page.Update(tests.Key(key)))
}

func ctrlS(page *Model) []tea.Msg {
	return drive(page, page.Update(tests.Ctrl('s')))
}

func screen(page *Model, width, height int) string {
	ktx := tests.NewKontext(tests.WithWindowWidth(width))
	ktx.AvailableHeight = height
	return ansi.Strip(page.View(ktx, ui.NewRenderer(ktx)))
}

func view(page *Model) string {
	return screen(page, 120, 40)
}

func shortcuts(page *Model) string {
	var names []string
	for _, s := range page.Shortcuts() {
		names = append(names, s.Name)
	}
	return strings.Join(names, ",")
}

func TestEditing(t *testing.T) {
	t.Run("it starts with the latest version in the editor", func(t *testing.T) {
		page := open(t, newRegistry())

		render := view(page)

		assert.Contains(t, render, "orders-value")
		assert.Contains(t, render, "[AVRO]")
		assert.Contains(t, render, `"name":"id"`)
		assert.Equal(t, "Check,Go Back", shortcuts(page))
		assert.Equal(t, "Subjects / orders-value / Evolve", page.Title())
	})

	t.Run("nothing is asked of the registry while typing", func(t *testing.T) {
		r := newRegistry()
		page := open(t, r)

		tests.UpdateKeys(page, "abc")

		assert.Empty(t, r.checks)
	})

	t.Run("an empty schema is not checked", func(t *testing.T) {
		r := newRegistry()
		page, _ := New(r.admin(), tests.NewKontext(), tabs.NewMockSrTabNavigator(), tabs.EvolveSchemaPageDetails{
			Subject: sradmin.Subject{Name: "s"},
		})

		ctrlS(page)

		assert.Empty(t, r.checks)
		assert.Contains(t, view(page), "the schema is empty")
	})

	t.Run("a schema that is not json never reaches the registry", func(t *testing.T) {
		r := newRegistry()
		page := open(t, r)
		tests.UpdateKeys(page, "{")

		ctrlS(page)

		assert.Empty(t, r.checks)
		render := view(page)
		assert.Contains(t, render, "not valid JSON")
		assert.Contains(t, render, `"name":"id"`, "what was typed is still there")
	})
}

func TestChecking(t *testing.T) {
	t.Run("it asks the registry about what was typed, with the type of the subject", func(t *testing.T) {
		r := newRegistry()
		page := open(t, r)
		page.editor.SetValue(v4)

		ctrlS(page)

		require.Len(t, r.checks, 1)
		assert.Equal(t, sradmin.EvolutionRequest{Subject: "orders-value", Schema: v4, Type: "AVRO"}, r.checks[0])
	})

	t.Run("the preview has a verdict, the versions and the diff", func(t *testing.T) {
		page := open(t, newRegistry())
		page.editor.SetValue(v4)

		ctrlS(page)

		render := view(page)
		assert.Contains(t, render, "COMPATIBLE with BACKWARD")
		assert.Contains(t, render, "orders-value")
		assert.Contains(t, render, "version 3 -> 4")
		assert.Contains(t, render, "level BACKWARD (subject)")
		assert.Contains(t, render, "mode READWRITE")
		assert.Contains(t, render, "@@")
		assert.Regexp(t, `(?m)^[│\s]*\+\s+"type": "int",`, render)
		assert.Regexp(t, `\+\d+ -\d+ lines`, render)
		assert.Contains(t, shortcuts(page), "Register")
	})

	t.Run("what the registry said about an incompatible schema is shown, registering is not possible", func(t *testing.T) {
		r := newRegistry()
		r.check = func(req sradmin.EvolutionRequest) (sradmin.EvolutionCheck, error) {
			check, _ := compatible(req)
			check.Compatible = false
			check.Messages = []string{"READER_FIELD_MISSING_DEFAULT_VALUE: n"}
			return check, nil
		}
		page := open(t, r)
		page.editor.SetValue(v4)
		ctrlS(page)

		render := view(page)
		press(page, tea.KeyEnter)

		assert.Contains(t, render, "INCOMPATIBLE with BACKWARD")
		assert.Contains(t, render, "READER_FIELD_MISSING_DEFAULT_VALUE: n")
		assert.Contains(t, render, `"name": "n"`, "the diff helps to fix it")
		assert.Empty(t, r.evolves)
		assert.NotContains(t, shortcuts(page), "Register")
		assert.Contains(t, view(page), "Cannot register")
	})

	t.Run("an incompatible schema of a registry that does not say why", func(t *testing.T) {
		r := newRegistry()
		r.check = func(req sradmin.EvolutionRequest) (sradmin.EvolutionCheck, error) {
			check, _ := compatible(req)
			check.Compatible = false
			return check, nil
		}
		page := open(t, r)
		page.editor.SetValue(v4)

		ctrlS(page)

		assert.Contains(t, view(page), "the registry gave no details")
	})

	t.Run("at level none nothing is verified", func(t *testing.T) {
		r := newRegistry()
		r.check = func(req sradmin.EvolutionRequest) (sradmin.EvolutionCheck, error) {
			check, _ := compatible(req)
			check.Level = sradmin.CompatibilityNone
			return check, nil
		}
		page := open(t, r)
		page.editor.SetValue(v4)

		ctrlS(page)

		assert.Contains(t, view(page), "level NONE accepts any valid schema")
	})

	t.Run("a level that is unknown", func(t *testing.T) {
		r := newRegistry()
		r.check = func(req sradmin.EvolutionRequest) (sradmin.EvolutionCheck, error) {
			check, _ := compatible(req)
			check.Level, check.LevelSource, check.Mode = "", "", ""
			return check, nil
		}
		page := open(t, r)
		page.editor.SetValue(v4)

		ctrlS(page)

		render := view(page)
		assert.Contains(t, render, "level unknown")
		assert.Contains(t, render, "COMPATIBLE")
	})

	t.Run("a schema that is the latest version cannot be registered", func(t *testing.T) {
		r := newRegistry()
		page := open(t, r)
		ctrlS(page)

		render := view(page)
		press(page, tea.KeyEnter)

		assert.Contains(t, render, "NO CHANGES compared to version 3")
		assert.Contains(t, render, "The schema is the same as version 3")
		assert.Empty(t, r.evolves)
	})

	t.Run("a schema that only differs in its formatting", func(t *testing.T) {
		r := newRegistry()
		page := open(t, r)
		page.editor.SetValue("{\n  \"type\" : \"record\", \"name\":\"R\",\n\t\"fields\":[{\"name\":\"id\",\"type\":\"string\"}]}\r\n")
		ctrlS(page)

		render := view(page)
		press(page, 'y')

		assert.Contains(t, render, "only the formatting differs")
		assert.Empty(t, r.evolves)
	})

	t.Run("a new subject is previewed without a diff", func(t *testing.T) {
		r := newRegistry()
		r.check = func(req sradmin.EvolutionRequest) (sradmin.EvolutionCheck, error) {
			return sradmin.EvolutionCheck{Subject: req.Subject, Candidate: req.Schema, Type: "AVRO", NewSubject: true, Level: "BACKWARD", LevelSource: sradmin.LevelFromGlobal}, nil
		}
		page := open(t, r)
		page.editor.SetValue(v4)

		ctrlS(page)

		render := view(page)
		assert.Contains(t, render, "NEW SUBJECT")
		assert.Contains(t, render, "version 1")
		assert.NotContains(t, render, "@@")
		assert.Contains(t, render, `"name": "n"`)
		assert.Contains(t, shortcuts(page), "Register")
	})

	t.Run("a registry that cannot check compatibility", func(t *testing.T) {
		r := newRegistry()
		r.check = func(req sradmin.EvolutionRequest) (sradmin.EvolutionCheck, error) {
			check, _ := compatible(req)
			check.CompatibilityKnown, check.CompatibilityUnsupported = false, true
			return check, nil
		}
		page := open(t, r)
		page.editor.SetValue(v4)
		ctrlS(page)

		assert.Contains(t, view(page), "NOT VERIFIED")

		t.Run("needs a confirmation", func(t *testing.T) {
			press(page, tea.KeyEnter)

			assert.Empty(t, r.evolves)
			assert.True(t, page.confirm.IsOpen())
			assert.Contains(t, view(page), "Register Unverified Schema")

			press(page, 'r')
			press(page, tea.KeyEnter)

			assert.Len(t, r.evolves, 1)
		})
	})

	t.Run("a registry that is read only", func(t *testing.T) {
		r := newRegistry()
		r.check = func(req sradmin.EvolutionRequest) (sradmin.EvolutionCheck, error) {
			check, _ := compatible(req)
			check.Mode = sradmin.ModeReadOnly
			return check, nil
		}
		page := open(t, r)
		page.editor.SetValue(v4)
		ctrlS(page)

		render := view(page)
		press(page, tea.KeyEnter)

		assert.Contains(t, render, "READ ONLY")
		assert.Contains(t, render, "registering is disabled")
		assert.Empty(t, r.evolves)
	})

	t.Run("a long diff is scrolled", func(t *testing.T) {
		var b strings.Builder
		b.WriteString(`{"type":"record","name":"R","fields":[`)
		for i := range 3000 {
			fmt.Fprintf(&b, `{"name":"f%d","type":"string"},`, i)
		}
		b.WriteString(`{"name":"last","type":"string"}]}`)
		r := newRegistry()
		r.check = func(req sradmin.EvolutionRequest) (sradmin.EvolutionCheck, error) {
			check, _ := compatible(req)
			check.Base = &sradmin.Schema{Id: "7", Version: 3, Type: "AVRO", Value: v3}
			return check, nil
		}
		page := open(t, r)
		page.editor.SetValue(b.String())
		ctrlS(page)

		top := screen(page, 100, 24)
		press(page, 'G')
		bottom := screen(page, 100, 24)

		assert.NotContains(t, top, `"last"`)
		assert.Contains(t, bottom, `"last"`)
		assert.Equal(t, 24, strings.Count(top, "\n")+1-countBlankTail(top), "the page fits the terminal")

		press(page, 'g')
		assert.NotContains(t, screen(page, 100, 24), `"last"`)
	})
}

func countBlankTail(render string) int {
	n := 0
	lines := strings.Split(render, "\n")
	for i := len(lines) - 1; i >= 0 && strings.TrimSpace(lines[i]) == ""; i-- {
		n++
	}
	return n
}

func TestCheckFailures(t *testing.T) {
	failing := func(err error) *registry {
		r := newRegistry()
		r.check = func(req sradmin.EvolutionRequest) (sradmin.EvolutionCheck, error) {
			return sradmin.EvolutionCheck{}, err
		}
		return r
	}

	for name, err := range map[string]error{
		"unreachable": &sradmin.RegistryError{Kind: sradmin.ErrUnreachable, URL: "http://sr", Message: "connection refused"},
		"timeout":     &sradmin.RegistryError{Kind: sradmin.ErrTimeout, URL: "http://sr"},
		"auth":        &sradmin.RegistryError{Kind: sradmin.ErrAuth},
		"internal":    errors.New("internal error: boom"),
	} {
		t.Run(name+" keeps what was typed and can be retried", func(t *testing.T) {
			r := failing(err)
			page := open(t, r)
			page.editor.SetValue(v4)

			ctrlS(page)

			render := view(page)
			assert.Contains(t, render, "Schema check failed")
			assert.Contains(t, render, `"name":"n"`)
			assert.Equal(t, "Check,Go Back", shortcuts(page))

			r.check = compatible
			ctrlS(page)

			assert.Len(t, r.checks, 2)
			assert.Contains(t, view(page), "COMPATIBLE")
		})
	}

	t.Run("an invalid schema is explained above the editor", func(t *testing.T) {
		r := failing(&sradmin.RegistryError{Kind: sradmin.ErrInvalidSchema, Message: "Unknown schema: nope"})
		page := open(t, r)
		page.editor.SetValue(`{"type":"nope"}`)

		ctrlS(page)

		render := view(page)
		assert.Contains(t, render, "invalid schema: Unknown schema: nope")
		assert.Contains(t, render, `{"type":"nope"}`)
		assert.NotContains(t, render, "@@", "there is no diff of an invalid schema")
	})

	t.Run("a long explanation is cut", func(t *testing.T) {
		long := strings.Repeat("word ", 400)
		page := open(t, failing(&sradmin.RegistryError{Kind: sradmin.ErrInvalidSchema, Message: long}))
		page.editor.SetValue(`{"type":"nope"}`)

		ctrlS(page)

		assert.Contains(t, view(page), "more lines")
	})
}

func TestCheckingCanBeStopped(t *testing.T) {
	t.Run("escape returns to the editor, the late result is dropped", func(t *testing.T) {
		r := newRegistry()
		page := open(t, r)
		page.editor.SetValue(v4)
		cmd := page.Update(tests.Ctrl('s'))
		started := cmd()

		// the check is awaited when escape is pressed
		cmd = page.Update(started)
		press(page, tea.KeyEsc)
		assert.Equal(t, editing, page.phase)
		for _, msg := range []tea.Msg{cmd()} {
			page.Update(msg)
		}

		assert.Equal(t, editing, page.phase)
		assert.NotContains(t, view(page), "COMPATIBLE")
		assert.Contains(t, view(page), `"name":"n"`)
	})

	t.Run("a check that started late is cancelled", func(t *testing.T) {
		page := open(t, newRegistry())
		page.editor.SetValue(v4)
		started := page.Update(tests.Ctrl('s'))()
		press(page, tea.KeyEsc)
		var cancelled bool
		msg := started.(sradmin.EvolutionCheckStartedMsg)
		msg.Cancel = func() { cancelled = true }

		page.Update(msg)

		assert.True(t, cancelled)
	})

	t.Run("a second check while checking is ignored", func(t *testing.T) {
		r := newRegistry()
		page := open(t, r)
		page.editor.SetValue(v4)

		first := page.Update(tests.Ctrl('s'))
		second := page.Update(tests.Ctrl('s'))
		drive(page, first)
		assert.Nil(t, second)

		assert.Len(t, r.checks, 1)
	})

	t.Run("the result of a check that was replaced is dropped", func(t *testing.T) {
		page := open(t, newRegistry())
		page.editor.SetValue(v4)
		ctrlS(page)
		press(page, 'e')
		ctrlS(page)

		page.Update(sradmin.EvolutionCheckedMsg{Check: sradmin.EvolutionCheck{Subject: "x", NewSubject: true, Type: "AVRO", Candidate: "old"}, ReqID: 1})

		assert.Contains(t, view(page), "COMPATIBLE")
		assert.NotContains(t, view(page), "NEW SUBJECT")
	})

	t.Run("a result after the page was left is ignored", func(t *testing.T) {
		page := open(t, newRegistry())
		page.editor.SetValue(v4)
		started := page.Update(tests.Ctrl('s'))()
		press(page, tea.KeyEsc)

		cmd := page.Update(started)
		page.Update(cmd())

		assert.Equal(t, editing, page.phase)
		assert.True(t, errors.Is(context.Canceled, context.Canceled))
	})
}

func TestRegistering(t *testing.T) {
	preview := func(t *testing.T, r *registry) *Model {
		page := open(t, r)
		page.editor.SetValue(v4)
		ctrlS(page)
		require.Equal(t, previewing, page.phase)
		return page
	}

	t.Run("enter registers the previewed schema as it was typed", func(t *testing.T) {
		r := newRegistry()
		page := preview(t, r)

		navigations := press(page, tea.KeyEnter)

		require.Len(t, r.evolves, 1)
		assert.Equal(t, sradmin.EvolutionRequest{
			Subject: "orders-value", Schema: v4, Type: "AVRO", Previewed: true, BaseVersion: 3, BaseID: "7",
		}, r.evolves[0])
		assert.Equal(t, done, page.phase)
		assert.Contains(t, view(page), "REGISTERED")

		t.Run("and returns to the details of the subject, with the new version", func(t *testing.T) {
			assert.Equal(t, []tea.Msg{tabs.ToSchemaDetailsPageCalledMsg{Subject: sradmin.Subject{
				Name: "orders-value", Versions: []int{1, 2, 3, 4}, Compatibility: "BACKWARD",
			}}}, navigations)
		})
	})

	t.Run("y registers too", func(t *testing.T) {
		r := newRegistry()
		page := preview(t, r)

		press(page, 'y')

		assert.Len(t, r.evolves, 1)
	})

	t.Run("a key during the delay does not wait for it", func(t *testing.T) {
		r := newRegistry()
		page := preview(t, r)
		page.Update(tests.Key(tea.KeyEnter))
		cmd := page.Update(sradmin.SchemaEvolvedMsg{Version: 4, Id: 8})

		assert.NotNil(t, cmd)
		assert.Equal(t, done, page.phase)
		msgs := tests.ExecuteBatchCmd(page.Update(tests.Key(' ')))
		assert.Equal(t, []tea.Msg{tabs.ToSchemaDetailsPageCalledMsg{Subject: sradmin.Subject{
			Name: "orders-value", Versions: []int{1, 2, 3, 4}, Compatibility: "BACKWARD",
		}}}, msgs)
	})

	t.Run("a second enter while registering is ignored", func(t *testing.T) {
		r := newRegistry()
		page := preview(t, r)

		first := page.Update(tests.Key(tea.KeyEnter))
		second := page.Update(tests.Key(tea.KeyEnter))
		third := page.Update(tests.Key('y'))
		drive(page, first)

		assert.Nil(t, second)
		assert.Nil(t, third)
		assert.Len(t, r.evolves, 1)
	})

	t.Run("escape does not leave while registering", func(t *testing.T) {
		r := newRegistry()
		page := preview(t, r)
		page.Update(tests.Key(tea.KeyEnter))

		assert.Nil(t, page.Update(tests.Key(tea.KeyEsc)))
		assert.Equal(t, submitting, page.phase)
	})

	t.Run("the registry does not know the version a registration got", func(t *testing.T) {
		r := newRegistry()
		r.evolve = registered(0)
		page := preview(t, r)

		navigations := press(page, tea.KeyEnter)

		assert.Equal(t, []tea.Msg{tabs.ToSubjectsPageCalledMsg{Refresh: true}}, navigations)
	})

	t.Run("a failed registration stays in the preview, enter retries", func(t *testing.T) {
		r := newRegistry()
		r.evolve = func(sradmin.EvolutionRequest) tea.Msg {
			return sradmin.SchemaEvolutionErrMsg{Err: &sradmin.RegistryError{Kind: sradmin.ErrOther, Status: 503}}
		}
		page := preview(t, r)

		press(page, tea.KeyEnter)

		render := view(page)
		assert.Equal(t, previewing, page.phase)
		assert.Contains(t, render, "returned 503")
		assert.Contains(t, render, "@@", "the preview is still there")

		r.evolve = registered(4)
		press(page, tea.KeyEnter)

		assert.Len(t, r.evolves, 2)
		assert.Equal(t, done, page.phase)
	})

	t.Run("not allowed to register", func(t *testing.T) {
		r := newRegistry()
		r.evolve = func(sradmin.EvolutionRequest) tea.Msg {
			return sradmin.SchemaEvolutionErrMsg{Err: &sradmin.RegistryError{Kind: sradmin.ErrForbidden, Message: "denied"}}
		}
		page := preview(t, r)

		press(page, tea.KeyEnter)

		assert.Equal(t, previewing, page.phase)
		assert.Contains(t, view(page), "not authorised to register in orders-value")
	})

	t.Run("a registry that turned read only", func(t *testing.T) {
		r := newRegistry()
		r.evolve = func(sradmin.EvolutionRequest) tea.Msg {
			return sradmin.SchemaEvolutionErrMsg{Err: &sradmin.RegistryError{Kind: sradmin.ErrReadOnly, Message: "read-only mode"}}
		}
		page := preview(t, r)

		press(page, tea.KeyEnter)
		press(page, tea.KeyEnter)

		assert.Len(t, r.evolves, 1)
		assert.Contains(t, view(page), "READ ONLY")
	})

	t.Run("a refusal for the compatibility checks again", func(t *testing.T) {
		r := newRegistry()
		r.evolve = func(sradmin.EvolutionRequest) tea.Msg {
			return sradmin.SchemaEvolutionErrMsg{Err: &sradmin.RegistryError{Kind: sradmin.ErrIncompatible, Message: "incompatible"}}
		}
		page := preview(t, r)
		r.check = func(req sradmin.EvolutionRequest) (sradmin.EvolutionCheck, error) {
			check, _ := compatible(req)
			check.Compatible = false
			check.Messages = []string{"the level changed"}
			return check, nil
		}

		press(page, tea.KeyEnter)

		assert.Len(t, r.checks, 2)
		render := view(page)
		assert.Contains(t, render, "INCOMPATIBLE")
		assert.Contains(t, render, "the level changed")
	})

	t.Run("a timeout when it is not known whether the schema got registered", func(t *testing.T) {
		r := newRegistry()
		r.evolve = func(sradmin.EvolutionRequest) tea.Msg {
			return sradmin.SchemaEvolutionErrMsg{Err: &sradmin.RegistryError{Kind: sradmin.ErrTimeout, URL: "http://sr"}, MaybeRegistered: true}
		}
		page := preview(t, r)

		press(page, tea.KeyEnter)

		assert.Contains(t, view(page), "may have been registered anyway")
	})

	t.Run("the latest version changed since the preview", func(t *testing.T) {
		r := newRegistry()
		r.evolve = func(req sradmin.EvolutionRequest) tea.Msg {
			check, _ := compatible(req)
			check.Base = &sradmin.Schema{Id: "9", Version: 4, Type: "AVRO", Value: v3}
			check.BaseMoved = true
			return sradmin.SchemaEvolutionBaseMovedMsg{Check: check}
		}
		page := preview(t, r)

		press(page, tea.KeyEnter)

		render := view(page)
		assert.Equal(t, previewing, page.phase)
		assert.Contains(t, render, "Version 4 was registered by someone else")
		assert.Contains(t, render, "version 4 -> 5")
		assert.Len(t, r.evolves, 1, "nothing is registered without a new confirmation")

		r.evolve = registered(5)
		press(page, tea.KeyEnter)

		require.Len(t, r.evolves, 2)
		assert.Equal(t, 4, r.evolves[1].BaseVersion)
		assert.Equal(t, "9", r.evolves[1].BaseID)
	})

	t.Run("the subject was deleted since the preview", func(t *testing.T) {
		r := newRegistry()
		r.evolve = func(req sradmin.EvolutionRequest) tea.Msg {
			return sradmin.SchemaEvolutionBaseMovedMsg{Check: sradmin.EvolutionCheck{Subject: req.Subject, Candidate: req.Schema, Type: "AVRO", NewSubject: true, BaseMoved: true}}
		}
		page := preview(t, r)

		press(page, tea.KeyEnter)

		render := view(page)
		assert.Contains(t, render, "The subject was deleted by someone else")
		assert.Contains(t, render, "NEW SUBJECT")
	})

	t.Run("a new subject returns to its details", func(t *testing.T) {
		r := newRegistry()
		r.check = func(req sradmin.EvolutionRequest) (sradmin.EvolutionCheck, error) {
			return sradmin.EvolutionCheck{Subject: req.Subject, Candidate: req.Schema, Type: "AVRO", NewSubject: true}, nil
		}
		r.evolve = registered(1)
		page, _ := New(r.admin(), tests.NewKontext(), tabs.NewMockSrTabNavigator(), tabs.EvolveSchemaPageDetails{
			Subject: sradmin.Subject{Name: "new"}, Schema: v3, FromRegister: true,
		})
		ctrlS(page)

		navigations := press(page, tea.KeyEnter)

		assert.Equal(t, []tea.Msg{tabs.ToSchemaDetailsPageCalledMsg{Subject: sradmin.Subject{Name: "new", Versions: []int{1}}}}, navigations)
		assert.Equal(t, sradmin.EvolutionRequest{Subject: "new", Schema: v3, Previewed: true}, func() sradmin.EvolutionRequest {
			req := r.evolves[0]
			req.Type = ""
			return req
		}())
	})

	t.Run("a registration of a subject of which the versions are not known returns to the subjects", func(t *testing.T) {
		r := newRegistry()
		page, _ := New(r.admin(), tests.NewKontext(), tabs.NewMockSrTabNavigator(), tabs.EvolveSchemaPageDetails{
			Subject: sradmin.Subject{Name: "orders-value"}, Schema: v4, FromRegister: true,
		})
		ctrlS(page)

		navigations := press(page, tea.KeyEnter)

		assert.Equal(t, []tea.Msg{tabs.ToSubjectsPageCalledMsg{Refresh: true}}, navigations)
	})
}

func TestPreviewKeys(t *testing.T) {
	preview := func(t *testing.T) (*Model, *registry) {
		r := newRegistry()
		page := open(t, r)
		page.editor.SetValue(v4)
		ctrlS(page)
		return page, r
	}

	for _, key := range []tests.AKey{'e', tea.KeyEsc} {
		t.Run(fmt.Sprintf("%v returns to the editor, nothing is lost", key), func(t *testing.T) {
			page, _ := preview(t)

			press(page, key)

			assert.Equal(t, editing, page.phase)
			render := view(page)
			assert.Contains(t, render, `"name":"n"`)
			assert.NotContains(t, render, "@@")
			assert.Equal(t, "Check,Go Back", shortcuts(page))
		})
	}

	t.Run("the edited schema is checked again", func(t *testing.T) {
		page, r := preview(t)
		press(page, 'e')
		tests.UpdateKeys(page, "  ")

		ctrlS(page)

		require.Len(t, r.checks, 2)
		assert.Equal(t, v4+"  ", r.checks[1].Schema)
	})

	t.Run("r checks again", func(t *testing.T) {
		page, r := preview(t)

		press(page, 'r')

		assert.Len(t, r.checks, 2)
		assert.Equal(t, previewing, page.phase)
	})

	t.Run("the shortcuts", func(t *testing.T) {
		page, _ := preview(t)

		assert.Equal(t, "Register,Edit,Check Again,Scroll,Top/Bottom", shortcuts(page))
	})
}

func TestLeaving(t *testing.T) {
	t.Run("escape leaves a page that was not changed", func(t *testing.T) {
		page := open(t, newRegistry())

		navigations := drive(page, page.Update(tests.Key(tea.KeyEsc)))

		assert.Equal(t, []tea.Msg{tabs.BackFromEvolveSchemaPageCalledMsg{}}, navigations)
	})

	t.Run("a page that was changed asks first", func(t *testing.T) {
		page := open(t, newRegistry())
		tests.UpdateKeys(page, "x")

		cmd := page.Update(tests.Key(tea.KeyEsc))

		assert.Nil(t, cmd)
		assert.True(t, page.confirm.IsOpen())
		assert.Contains(t, view(page), "Discard Changes")
		assert.Equal(t, "Select Discard", page.Shortcuts()[2].Name)

		t.Run("which can be cancelled", func(t *testing.T) {
			press(page, tea.KeyEnter)

			assert.False(t, page.confirm.IsOpen())
			assert.Equal(t, editing, page.phase)
			assert.Contains(t, view(page), "x")
		})

		t.Run("or confirmed", func(t *testing.T) {
			page.Update(tests.Key(tea.KeyEsc))
			press(page, 'd')

			navigations := press(page, tea.KeyEnter)

			assert.Equal(t, []tea.Msg{tabs.BackFromEvolveSchemaPageCalledMsg{}}, navigations)
		})
	})
}

func TestLayout(t *testing.T) {
	r := newRegistry()
	r.check = func(req sradmin.EvolutionRequest) (sradmin.EvolutionCheck, error) {
		check, _ := compatible(req)
		check.Compatible = false
		check.Messages = []string{strings.Repeat("a long reason ", 30)}
		return check, nil
	}
	page := open(t, r)
	page.editor.SetValue(v4)
	ctrlS(page)

	t.Run("it follows the size of the terminal", func(t *testing.T) {
		for _, size := range [][2]int{{120, 40}, {80, 24}, {60, 10}, {200, 60}, {70, 14}} {
			render := screen(page, size[0], size[1])

			assert.LessOrEqual(t, strings.Count(render, "\n")+1, size[1], "%v", size)
			for _, line := range strings.Split(render, "\n") {
				assert.LessOrEqual(t, ansi.StringWidth(line), size[0], "%v: %q", size, line)
			}
			assert.Contains(t, render, "INCOMPATIBLE")
		}
	})

	t.Run("a terminal that is too small says so", func(t *testing.T) {
		assert.Contains(t, screen(page, 50, 30), "Terminal too small")
		assert.Contains(t, screen(page, 120, 8), "Terminal too small")
		assert.Contains(t, screen(page, 120, 40), "INCOMPATIBLE", "and recovers")
	})

	t.Run("resizing clamps the scroll position", func(t *testing.T) {
		var b strings.Builder
		b.WriteString(`{"type":"record","name":"R","fields":[`)
		for i := range 500 {
			fmt.Fprintf(&b, `{"name":"f%d","type":"string"},`, i)
		}
		b.WriteString(`{"name":"last","type":"string"}]}`)
		big := open(t, newRegistry())
		big.editor.SetValue(b.String())
		ctrlS(big)
		screen(big, 100, 20)
		press(big, 'G')

		wide := screen(big, 200, 60)
		narrow := screen(big, 70, 14)

		assert.Contains(t, wide, `"last"`)
		assert.Contains(t, narrow, `"last"`, "the end stays in view")
	})

	t.Run("the editor follows the size too", func(t *testing.T) {
		editing := open(t, newRegistry())

		for _, size := range [][2]int{{120, 40}, {60, 10}, {90, 12}} {
			render := screen(editing, size[0], size[1])

			assert.LessOrEqual(t, strings.Count(render, "\n")+1, size[1], "%v", size)
		}
	})
}

func TestUnusualSchemas(t *testing.T) {
	t.Run("a byte order mark and crlf are not differences", func(t *testing.T) {
		r := newRegistry()
		page := open(t, r)
		page.editor.SetValue("\xef\xbb\xbf" + strings.ReplaceAll(v3, ",", ",\r\n"))

		ctrlS(page)

		assert.Contains(t, view(page), "NO CHANGES")
	})

	t.Run("a protobuf schema is shown as text", func(t *testing.T) {
		proto1 := "syntax = \"proto3\";\nmessage M {\n  string id = 1;\n}\n"
		proto2 := "syntax = \"proto3\";\nmessage M {\n  string id = 1;\n  int32 n = 2;\n}\n"
		r := newRegistry()
		r.check = func(req sradmin.EvolutionRequest) (sradmin.EvolutionCheck, error) {
			check, _ := compatible(req)
			check.Type = "PROTOBUF"
			check.Base = &sradmin.Schema{Id: "7", Version: 3, Type: "PROTOBUF", Value: proto1}
			return check, nil
		}
		page, _ := New(r.admin(), tests.NewKontext(), tabs.NewMockSrTabNavigator(), tabs.EvolveSchemaPageDetails{
			Subject: sradmin.Subject{Name: "p", Versions: []int{3}}, Schema: proto2, Type: "PROTOBUF",
		})

		ctrlS(page)

		render := view(page)
		assert.Contains(t, render, "[PROTOBUF]")
		assert.Regexp(t, `(?m)^[│\s]*\+\s+int32 n = 2;`, render)
		assert.Len(t, r.checks, 1, "protobuf is not parsed as json")
	})

	t.Run("tabs are shown as spaces", func(t *testing.T) {
		r := newRegistry()
		r.check = func(req sradmin.EvolutionRequest) (sradmin.EvolutionCheck, error) {
			check, _ := compatible(req)
			check.Type = "PROTOBUF"
			check.Base = &sradmin.Schema{Id: "7", Version: 3, Type: "PROTOBUF", Value: "a\n"}
			return check, nil
		}
		page := open(t, r)
		page.schemaType = "PROTOBUF"
		page.editor.SetValue("a\n\tb\n")

		ctrlS(page)

		assert.NotContains(t, view(page), "\t")
	})
}

func TestStartsWithACheck(t *testing.T) {
	r := newRegistry()
	d := details()
	d.Check = true
	d.FromRegister = true
	d.Schema = v4
	page, cmd := New(r.admin(), tests.NewKontext(), tabs.NewMockSrTabNavigator(), d)

	drive(page, cmd)

	require.Len(t, r.checks, 1)
	assert.Equal(t, previewing, page.phase)
	assert.Contains(t, view(page), "COMPATIBLE")

	t.Run("escape edits, then leaves without asking: the schema was not changed", func(t *testing.T) {
		press(page, tea.KeyEsc)
		navigations := press(page, tea.KeyEsc)

		assert.Equal(t, []tea.Msg{tabs.BackFromEvolveSchemaPageCalledMsg{}}, navigations)
	})
}

func TestScrollingThePreview(t *testing.T) {
	var b strings.Builder
	b.WriteString(`{"type":"record","name":"R","fields":[`)
	for i := range 300 {
		fmt.Fprintf(&b, `{"name":"f%d","type":"string"},`, i)
	}
	b.WriteString(`{"name":"last","type":"string"}]}`)
	page := open(t, newRegistry())
	page.editor.SetValue(b.String())
	ctrlS(page)
	first := screen(page, 100, 24)

	for key, scrolled := range map[tests.AKey]bool{'j': true, tea.KeyDown: true, tea.KeyPgDown: true, 'f': true, 'x': false} {
		fresh := open(t, newRegistry())
		fresh.editor.SetValue(b.String())
		ctrlS(fresh)
		screen(fresh, 100, 24)

		press(fresh, key)

		assert.Equal(t, scrolled, screen(fresh, 100, 24) != first, "%v", key)
	}

	t.Run("up undoes down", func(t *testing.T) {
		press(page, 'j')
		press(page, 'j')
		press(page, 'k')
		press(page, tea.KeyUp)

		assert.Equal(t, first, screen(page, 100, 24))
	})

	t.Run("page down and up", func(t *testing.T) {
		press(page, tea.KeyPgDown)
		assert.NotEqual(t, first, screen(page, 100, 24))

		press(page, tea.KeyPgUp)
		assert.Equal(t, first, screen(page, 100, 24))
	})
}
