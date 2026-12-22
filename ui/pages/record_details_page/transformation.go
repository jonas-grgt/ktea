package record_details_page

import (
	"errors"
	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/transformation"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// refreshTransformation applies the transformation of the decoder of the record, and shows the
// transformed or the original value.
func (m *Model) refreshTransformation() {
	m.transformed = ""
	if m.err == nil && m.transformer != nil {
		out, ok, err := m.transformer.Transform(m.topicName(), m.record.Payload.RuleID, m.record.Payload.Value)
		switch {
		case err != nil:
			m.notifierCmdbar.Notifier.ShowError(err)
		case ok:
			m.transformed = out
		}
	}
	m.setPayload()
}

// setPayload renders the value that is shown, with what matched the search marked.
func (m *Model) setPayload() {
	value := m.record.Payload.Value
	if m.transformed != "" && !m.showOriginal {
		value = m.transformed
	}
	m.payload = ui.HighlightValue(ui.PrettyPrintJson(value), m.filter)
	m.matchLines, m.matchIdx = matchLines(m.payload, m.filter), -1
}

func (m *Model) toggleOriginal() {
	if m.transformed == "" {
		return
	}
	m.showOriginal = !m.showOriginal
	m.setPayload()
	m.resetViews()
}

// transformationMarker tells in the title which value is shown, empty if there is no transformation.
func (m *Model) transformationMarker() string {
	switch {
	case m.transformed == "":
		return ""
	case m.showOriginal:
		return " [ original ]"
	default:
		return " [ transformed ]"
	}
}

func (m *Model) transformShortcuts() []statusbar.Shortcut {
	var shortcuts []statusbar.Shortcut
	if m.err == nil && m.record.Payload.RuleID != "" {
		shortcuts = append(shortcuts, statusbar.Shortcut{Name: "Transform", Keybinding: keymap.Hint(detailsTransform)})
	}
	if m.transformed != "" {
		name := "Show Original"
		if m.showOriginal {
			name = "Show Transformed"
		}
		shortcuts = append(shortcuts, statusbar.Shortcut{Name: name, Keybinding: keymap.Hint(detailsToggleOriginal)})
	}
	return shortcuts
}

func transformationStore() transformation.Store {
	return transformation.Store{Dir: config.TransformationsDir()}
}

// openTransformEditor edits the transformation of the decoder of the record.
func (m *Model) openTransformEditor() {
	if m.err != nil || m.record.Payload.RuleID == "" || m.transformer == nil {
		m.notifierCmdbar.Notifier.ShowError(errors.New("only records decoded by a protobuf rule or an Avro schema can be transformed"))
		return
	}
	cluster := m.config.ActiveCluster()
	if cluster == nil {
		return
	}
	history, err := transformationStore().Load(cluster.Name, m.topicName(), m.record.Payload.RuleID)
	if err != nil {
		m.notifierCmdbar.Notifier.ShowError(err)
		return
	}
	m.transformEditor = newTransformEditor(m.record.Payload.Value, transformEditorFilter(history))
}

// updateTransformEditor handles the keys of the open editor, all other keys go to its field.
func (m *Model) updateTransformEditor(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case keymap.Matches(msg, transformClose):
		m.transformEditor = nil
		return nil
	case keymap.Matches(msg, transformSave):
		return m.saveTransformation()
	}
	return m.transformEditor.update(msg)
}

// saveTransformation applies the filter to the records of the decoder from now on. Filters that
// fail on the shown record are not saved.
func (m *Model) saveTransformation() tea.Cmd {
	filter := strings.TrimSpace(m.transformEditor.filter)
	if _, err := transformation.Transform(filter, m.record.Payload.Value); err != nil {
		m.notifierCmdbar.Notifier.ShowError(err)
		return nil
	}
	cluster := m.config.ActiveCluster()
	if cluster == nil {
		return nil
	}
	_, err := transformationStore().Append(cluster.Name, m.topicName(), m.record.Payload.RuleID, transformation.Entry{
		Applied: time.Now(),
		Filter:  filter,
	})
	if err != nil {
		m.notifierCmdbar.Notifier.ShowError(err)
		return nil
	}

	m.transformEditor = nil
	m.transformer.Invalidate(m.topicName())
	m.showOriginal = false
	m.refreshTransformation()
	m.resetViews()
	m.notifierCmdbar.Notifier.ShowSuccessMsg("Transformation saved")
	return m.notifierCmdbar.Notifier.AutoHideCmd("record-details-page")
}
