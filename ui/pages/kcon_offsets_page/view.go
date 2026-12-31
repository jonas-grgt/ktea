package kcon_offsets_page

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/jonas-grgt/ktea/kcadmin"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/banner"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/diff"
)

func (m *Model) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	head := ""
	if level, text := m.message(); text != "" {
		head = banner.Render(level, text, ktx.WindowWidth)
		ktx.AvailableHeight -= lipgloss.Height(head)
	}
	m.vp.SetWidth(ktx.WindowWidth - 3)
	m.vp.SetHeight(ktx.AvailableHeight - 2)
	m.vp.SetContent(m.content(ktx.WindowWidth - 4))
	return ui.JoinVertical(lipgloss.Top, head, renderer.RenderWithStyle(m.vp.View(), styles.TextViewPort))
}

func (m *Model) content(width int) string {
	if m.phase == reviewing || m.changing() {
		return strings.Join(diff.Render(diff.Lines(m.offsets, m.edited), width), "\n")
	}
	if m.phase == finished && m.outcome.details != "" {
		return strings.ReplaceAll(m.outcome.details, "\t", "    ")
	}
	switch {
	case m.offsets != "":
		// highlighted on every render to follow the theme
		return ui.PrettyPrintJson(m.offsets)
	case m.notice != nil:
		return ""
	default:
		return styles.FG(styles.Current.TextMuted).Render("Loading offsets…")
	}
}

// message tells how far a change is, or how it ended. It is empty when there is nothing to tell.
func (m *Model) message() (banner.Level, string) {
	switch {
	case m.phase == reviewing:
		return banner.Warning, m.review()
	case m.changing():
		return banner.Progress, strings.Join([]string{m.stopLine(), m.changeLine(), m.startLine()}, "\n")
	case m.phase == finished:
		text := m.outcome.level.Mark() + m.outcome.title
		if m.stillStopped {
			text += ". " + keymap.Hint(actionStart) + " tries to start it again"
		}
		return m.outcome.level, text
	case m.notice != nil:
		return m.notice.level, m.notice.level.Mark() + m.notice.title
	default:
		return banner.Progress, ""
	}
}

func (m *Model) review() string {
	enter, partitions := keymap.Hint(actionApply), count(m.count, "partition")
	var does string
	switch m.target() {
	case kcadmin.Stopped:
		does = fmt.Sprintf("%s changes %s, %s stays stopped", enter, partitions, m.connector)
	case kcadmin.Paused:
		does = fmt.Sprintf("%s stops %s, changes %s and pauses it again", enter, m.connector, partitions)
	default:
		does = fmt.Sprintf("%s stops %s, changes %s and starts it again", enter, m.connector, partitions)
	}
	return "Not changed yet: " + does + "\nGoing back repeats records, going forward skips them."
}

func (m *Model) stopLine() string {
	switch {
	case m.phase == stopping:
		waiting := ""
		if n := len(m.status.Tasks); n > 0 {
			waiting = ", " + count(n, "task") + " still stopping"
		}
		return fmt.Sprintf("%sStopping %s%s (%s left, then nothing is changed)",
			banner.Progress.Mark(), m.connector, waiting, m.left())
	case m.stopFailed:
		return banner.Failure.Mark() + m.connector + " was not stopped"
	default:
		return banner.Success.Mark() + m.connector + " is stopped"
	}
}

func (m *Model) changeLine() string {
	what := "the offsets of " + count(m.count, "partition")
	switch {
	case m.phase == stopping:
		return "· Change " + what
	case m.phase == changing:
		return fmt.Sprintf("%sChanging %s (%s)", banner.Progress.Mark(), what, seconds(time.Since(m.since)))
	case m.stopFailed:
		return "· Nothing is changed"
	default:
		return m.change.level.Mark() + m.change.title
	}
}

func (m *Model) startLine() string {
	does, doing := "Start "+m.connector+" again", "Starting "+m.connector+" again"
	switch m.target() {
	case kcadmin.Stopped:
		return "· " + m.connector + " stays stopped"
	case kcadmin.Paused:
		does, doing = "Pause "+m.connector+" again", "Pausing "+m.connector+" again"
	}
	if m.phase != starting {
		return "· " + does
	}
	tasks := ""
	if n := len(m.status.Tasks); n > 0 {
		tasks = fmt.Sprintf(", %d/%d tasks running", runningTasks(m.status), n)
	}
	return fmt.Sprintf("%s%s%s (%s left)", banner.Progress.Mark(), doing, tasks, m.left())
}

func (m *Model) left() string {
	return seconds(max(time.Until(m.deadline), 0) + time.Second/2)
}

func seconds(d time.Duration) string {
	return fmt.Sprintf("%ds", int(d.Seconds()))
}

func (m *Model) Shortcuts() []statusbar.Shortcut {
	edit := statusbar.Shortcut{Name: "Edit", Keybinding: keymap.Hint(actionEdit)}
	again := statusbar.Shortcut{Name: "Edit Again", Keybinding: keymap.Hint(actionEdit)}
	back := func(name string) statusbar.Shortcut {
		return statusbar.Shortcut{Name: name, Keybinding: keymap.Hint(actionBack)}
	}
	switch {
	case m.phase == editing || m.changing():
		return nil
	case m.phase == opening:
		return []statusbar.Shortcut{back("Cancel")}
	case m.phase == reviewing:
		return []statusbar.Shortcut{{Name: "Apply", Keybinding: keymap.Hint(actionApply)}, again, back("Discard")}
	case m.phase == finished && m.stillStopped:
		return []statusbar.Shortcut{{Name: "Start Again", Keybinding: keymap.Hint(actionStart)}, back("Back to Offsets")}
	case m.phase == finished && m.pending != "":
		return []statusbar.Shortcut{again, back("Discard")}
	case m.phase == finished:
		return []statusbar.Shortcut{edit, back("Back to Offsets")}
	default:
		return []statusbar.Shortcut{
			edit,
			{Name: "Copy Offsets", Keybinding: keymap.Hint(actionCopy)},
			{Name: "Refresh", Keybinding: keymap.Hint(actionRefresh)},
			back("Go Back"),
		}
	}
}
