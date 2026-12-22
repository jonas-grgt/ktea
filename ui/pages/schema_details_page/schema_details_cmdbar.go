package schema_details_page

import (
	tea "charm.land/bubbletea/v2"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/sradmin"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/cmdbar"
	"github.com/jonas-grgt/ktea/ui/components/notifier"
	"strconv"
)

var actionDeleteVersion = keymap.Define("schema_details.delete", "schema_details", "f2")

type CmdBar struct {
	notifierWidget cmdbar.CmdBar
	active         cmdbar.CmdBar
}

func (c *CmdBar) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	if c.active != nil {
		return c.active.View(ktx, renderer)
	}
	return ""
}

func (c *CmdBar) Update(msg tea.Msg) (tea.Msg, tea.Cmd) {
	// when the notifier is active and has priority (because of a loading spinner) it should handle all msgs
	if c.active == c.notifierWidget {
		if c.notifierWidget.(*cmdbar.NotifierCmdBar).Notifier.HasPriority() {
			active, pmsg, cmd := c.active.Update(msg)
			if !active {
				c.active = nil
			}
			return pmsg, cmd
		}
	}

	// notifier was not actively spinning
	// if it is able to handle the msg it will return nil and the processing can stop
	active, pmsg, cmd := c.notifierWidget.Update(msg)
	if active && pmsg == nil {
		c.active = c.notifierWidget
		return msg, cmd
	}

	if c.active != nil {
		active, pmsg, cmd := c.active.Update(msg)
		if !active {
			c.active = nil
		}
		return pmsg, cmd
	}
	return msg, nil
}

func NewCmdBar(schemaDeletedNotifier cmdbar.NotificationHandler[sradmin.SchemaDeletedMsg]) *CmdBar {
	schemaListingStartedNotifier := func(msg sradmin.SchemaListingStarted, m *notifier.Model) (bool, tea.Cmd) {
		cmd := m.SpinWithLoadingMsg("Loading schema")
		return true, cmd
	}
	schemaListedNotifier := func(msg sradmin.SchemasListed, m *notifier.Model) (bool, tea.Cmd) {
		m.Idle()
		return false, nil
	}
	schemaDeletionStartedNotifier := func(msg sradmin.SchemaDeletionStartedMsg, m *notifier.Model) (bool, tea.Cmd) {
		cmd := m.SpinWithLoadingMsg("Deleting schema version " + strconv.Itoa(msg.Version))
		return true, cmd
	}

	notifierCmdBar := cmdbar.NewNotifierCmdBar("schema-details-cmd-bar")
	cmdbar.BindNotificationHandler(notifierCmdBar, schemaListingStartedNotifier)
	cmdbar.BindNotificationHandler(notifierCmdBar, schemaDeletionStartedNotifier)
	cmdbar.BindNotificationHandler(notifierCmdBar, schemaDeletedNotifier)
	cmdbar.BindNotificationHandler(notifierCmdBar, schemaListedNotifier)
	cmdbar.BindNotificationHandler(notifierCmdBar, func(msg SchemaCopiedMsg, m *notifier.Model) (bool, tea.Cmd) {
		m.ShowSuccessMsg("Schema copied")
		return true, m.AutoHideCmd("schema-details-cmd-bar")
	})
	cmdbar.BindNotificationHandler(notifierCmdBar, func(msg CopyErrorMsg, m *notifier.Model) (bool, tea.Cmd) {
		m.ShowErrorMsg("Copy failed", msg.Err)
		return true, m.AutoHideCmd("schema-details-cmd-bar")
	})

	return &CmdBar{
		notifierWidget: notifierCmdBar,
		active:         notifierCmdBar,
	}
}
