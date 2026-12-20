package sr_tab

import (
	"errors"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"ktea/sradmin"
	"ktea/tests"
	"ktea/ui/components/statusbar"
)

func TestSubjectListingReachesSubjectsPageWhileAnotherPageIsActive(t *testing.T) {
	ktx := tests.NewKontext()

	t.Run("listing error", func(t *testing.T) {
		m, _ := New(sradmin.NewMock(), ktx, statusbar.New())
		m.ToCreateSubjectPage()

		m.Update(sradmin.SubjectListingErrorMsg{Err: errors.New("registry unreachable")})

		m.ToSubjectsPage(false)
		render := ansi.Strip(m.View(ktx, tests.Renderer))
		assert.Contains(t, render, "registry unreachable")
		assert.NotContains(t, render, "Loading subjects")
	})

	t.Run("listed subjects", func(t *testing.T) {
		m, _ := New(sradmin.NewMock(), ktx, statusbar.New())
		m.ToCreateSubjectPage()

		m.Update(sradmin.SubjectsListedMsg{Subjects: []sradmin.Subject{{Name: "orders-value", Versions: []int{1}}}})

		m.ToSubjectsPage(false)
		assert.Contains(t, ansi.Strip(m.View(ktx, tests.Renderer)), "orders-value")
	})
}
