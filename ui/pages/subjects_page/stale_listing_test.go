package subjects_page

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonas-grgt/ktea/sradmin"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/tabs"
)

// fakeSrClient returns subject listings whose outcome is set by the test before they are awaited.
type fakeSrClient struct {
	*sradmin.MockSrAdmin
	outcomes []func() sradmin.SubjectListingStartedMsg
	calls    int
}

func (f *fakeSrClient) ListSubjects() tea.Msg {
	outcome := f.outcomes[f.calls]
	f.calls++
	return outcome()
}

func subjects(names ...string) func() sradmin.SubjectListingStartedMsg {
	return func() sradmin.SubjectListingStartedMsg {
		var s []sradmin.Subject
		for _, n := range names {
			s = append(s, sradmin.Subject{Name: n, Versions: []int{1}})
		}
		return sradmin.NewSubjectListingStartedMsg(s, nil)
	}
}

func failure(err error) func() sradmin.SubjectListingStartedMsg {
	return func() sradmin.SubjectListingStartedMsg {
		return sradmin.NewSubjectListingStartedMsg(nil, err)
	}
}

func started(t *testing.T, cmd tea.Cmd) sradmin.SubjectListingStartedMsg {
	t.Helper()
	for _, msg := range tests.ExecuteBatchCmd(cmd) {
		if s, ok := msg.(sradmin.SubjectListingStartedMsg); ok {
			return s
		}
	}
	t.Fatal("no listing started")
	return sradmin.SubjectListingStartedMsg{}
}

func newPage(outcomes ...func() sradmin.SubjectListingStartedMsg) (*Model, tea.Cmd) {
	return New(&fakeSrClient{MockSrAdmin: sradmin.NewMock(), outcomes: outcomes}, tabs.NewMockSrTabNavigator())
}

func TestListingIsTagged(t *testing.T) {
	page, cmd := newPage(subjects(), subjects())
	assert.NotZero(t, started(t, cmd).ReqID)
	assert.NotZero(t, started(t, page.Update(tests.Key(tea.KeyF5))).ReqID)
}

// Pressing F5 twice starts two listings; the first one may complete last.
func TestDropsResultsOfAReplacedListing(t *testing.T) {
	run := func(t *testing.T, firstOutcome func() sradmin.SubjectListingStartedMsg) *Model {
		page, cmd := newPage(subjects("initial"), firstOutcome, subjects("orders-new", "payments-new"))
		page.Update(started(t, cmd))
		first := started(t, page.Update(tests.Key(tea.KeyF5)))
		page.Update(first)
		second := started(t, page.Update(tests.Key(tea.KeyF5)))
		page.Update(second)

		page.Update(second.AwaitCompletion())
		page.Update(tests.Key('/'))
		tests.UpdateKeys(page, "payments")

		assert.Nil(t, page.Update(first.AwaitCompletion()))
		return page
	}

	assertNewSubjectsSearched := func(t *testing.T, page *Model) {
		render := ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))
		assert.Contains(t, render, "payments-new")
		assert.NotContains(t, render, "orders-new", "the search was reset")
		assert.NotContains(t, render, "old-subject")
		assert.NotContains(t, render, "boom")
		assert.NotContains(t, render, "Loading")
	}

	t.Run("listed", func(t *testing.T) {
		assertNewSubjectsSearched(t, run(t, subjects("old-subject")))
	})

	t.Run("failed", func(t *testing.T) {
		assertNewSubjectsSearched(t, run(t, failure(errors.New("boom"))))
	})

	t.Run("started after the newer one completed", func(t *testing.T) {
		page, cmd := newPage(subjects("old-subject"), subjects("new-subject"))
		first := started(t, cmd)
		second := started(t, page.Update(tests.Key(tea.KeyF5)))
		page.Update(second)
		page.Update(second.AwaitCompletion())

		await := page.Update(first)

		assert.NotContains(t, ansi.Strip(page.View(tests.NewKontext(), tests.Renderer)), "Loading")
		require.NotNil(t, await, "the stale listing is still awaited")
		result := await()
		assert.Equal(t, first.ReqID, result.(sradmin.SubjectsListedMsg).ReqID)
		page.Update(result)
		assert.NotContains(t, ansi.Strip(page.View(tests.NewKontext(), tests.Renderer)), "old-subject")
	})
}
