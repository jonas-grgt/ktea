package consume_page

import (
	tea "charm.land/bubbletea/v2"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/cmdbar"
	"github.com/jonas-grgt/ktea/ui/components/notifier"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
)

// recordsSort opens the sort bar, it is active next to the keys of the records list.
var recordsSort = keymap.Define("records.sort", "records", "f3")

type ConsumptionCmdBar struct {
	notifierWidget cmdbar.CmdBar
	active         cmdbar.CmdBar
	sortByCBar     *cmdbar.SortByCmdBar
}

func (c *ConsumptionCmdBar) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	if c.active != nil {
		return c.active.View(ktx, renderer)
	}
	return renderer.Render("")
}

func (c *ConsumptionCmdBar) Update(msg tea.Msg) tea.Cmd {
	// when notifier is active it is receiving priority to handle messages
	// until a message comes in that deactivates the notifier
	if c.active == c.notifierWidget {
		c.active = c.notifierWidget
		active, _, cmd := c.active.Update(msg)
		if !active {
			c.active = nil
		}
		return cmd
	}

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case keymap.Matches(msg, recordsSort):
			// toggled here, the sort bar itself only knows the key of cmdbar.sort
			c.sortByCBar.Active = !c.sortByCBar.Active
			if !c.sortByCBar.Active {
				c.active = nil
			} else {
				c.active = c.sortByCBar
			}
			return nil
		default:
			if c.active != nil {
				active, _, cmd := c.active.Update(msg)
				if !active {
					c.active = nil
				}
				return cmd
			}
		}
	}

	switch msg := msg.(type) {
	case *kadmin.ReadingStartedMsg:
		c.active = c.notifierWidget
		_, _, cmd := c.active.Update(msg)
		return cmd
	}

	return nil
}

// IsFocussed reports whether the cmdbar takes the keyboard input. The consumption progress only
// shows the state, so the records can be browsed while they are read.
func (c *ConsumptionCmdBar) IsFocussed() bool {
	return c.active != nil && c.active != c.notifierWidget && c.active.IsFocussed()
}

func (c *ConsumptionCmdBar) Shortcuts() []statusbar.Shortcut {
	if c.active == nil {
		return nil
	}
	return c.active.Shortcuts()
}

func (c *ConsumptionCmdBar) IsSorting() bool {
	return c.active == c.sortByCBar
}

func NewConsumptionCmdbar() *ConsumptionCmdBar {
	readingStartedNotifier := func(msg *kadmin.ReadingStartedMsg, m *notifier.Model) (bool, tea.Cmd) {
		return true, m.SpinWithLoadingMsg("Consuming")
	}
	regainedFocusNotifier := func(msg ui.RegainedFocusMsg, m *notifier.Model) (bool, tea.Cmd) {
		// keep showing why reading stopped
		if m.State == notifier.Err {
			return true, nil
		}
		return true, m.SpinWithLoadingMsg("Consuming")
	}
	consumptionEndedNotifier := func(msg kadmin.ConsumptionEndedMsg, m *notifier.Model) (bool, tea.Cmd) {
		m.Idle()
		return false, nil
	}
	emptyTopicMsgHandler := func(_ kadmin.EmptyTopicMsg, m *notifier.Model) (bool, tea.Cmd) {
		m.Idle()
		return false, nil
	}
	noRecordFoundMsgHandler := func(_ kadmin.NoRecordsFound, m *notifier.Model) (bool, tea.Cmd) {
		m.Idle()
		return false, nil
	}
	readingErrorHandler := func(msg kadmin.ReadingErrorMsg, m *notifier.Model) (bool, tea.Cmd) {
		m.ShowErrorMsg("Unable to read records", msg.Err)
		return true, nil
	}
	notifierCmdBar := cmdbar.NewNotifierCmdBar("consumption-bar")
	cmdbar.BindNotificationHandler(notifierCmdBar, readingErrorHandler)
	cmdbar.BindNotificationHandler(notifierCmdBar, readingStartedNotifier)
	cmdbar.BindNotificationHandler(notifierCmdBar, consumptionEndedNotifier)
	cmdbar.BindNotificationHandler(notifierCmdBar, emptyTopicMsgHandler)
	cmdbar.BindNotificationHandler(notifierCmdBar, noRecordFoundMsgHandler)
	cmdbar.BindNotificationHandler(notifierCmdBar, regainedFocusNotifier)

	sortByCmdBar := cmdbar.NewSortByCmdBar(
		[]cmdbar.SortLabel{
			{
				Label:     "Key",
				Direction: cmdbar.Asc,
			},
			{
				Label:     "Timestamp",
				Direction: cmdbar.Desc,
			},
			{
				Label:     "Partition",
				Direction: cmdbar.Desc,
			},
			{
				Label:     "Offset",
				Direction: cmdbar.Desc,
			},
			{
				Label:     sizeColumnTitle,
				Direction: cmdbar.Desc,
			},
		},
		cmdbar.WithInitialSortColumn("Timestamp", cmdbar.Desc),
	)

	return &ConsumptionCmdBar{
		notifierWidget: notifierCmdBar,
		sortByCBar:     sortByCmdBar,
	}
}
