package consume_page

import (
	"context"
	"errors"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/tabs"
)

func newStartedMsg() *kadmin.ReadingStartedMsg {
	_, cancel := context.WithCancel(context.Background())
	return &kadmin.ReadingStartedMsg{
		ConsumerRecord: make(chan kadmin.ConsumerRecord, 1),
		EmptyTopic:     make(chan bool, 1),
		NoRecordsFound: make(chan bool, 1),
		Err:            make(chan error, 1),
		CancelFunc:     cancel,
	}
}

func newReadingPage() *Model {
	topic := &kadmin.ListedTopic{Name: "orders", PartitionCount: 1}
	page, _ := New(testConfig(), &recordingReader{}, nil, kadmin.NewDefaultReadDetails(topic), topic, false, tabs.NewMockTopicsTabNavigator())
	return page.(*Model)
}

// A search replaced by a newer one can still report its outcome, it must not end the newer one.
func TestIgnoresOutcomeOfReplacedRead(t *testing.T) {
	outcomes := map[string]func(a *kadmin.ReadingStartedMsg){
		"no records found": func(a *kadmin.ReadingStartedMsg) { a.NoRecordsFound <- true },
		"empty topic":      func(a *kadmin.ReadingStartedMsg) { a.EmptyTopic <- true },
		"error":            func(a *kadmin.ReadingStartedMsg) { a.Err <- errors.New("broker gone") },
	}

	for name, outcome := range outcomes {
		t.Run(name, func(t *testing.T) {
			m := newReadingPage()
			ktx := tests.NewKontext()

			readA := newStartedMsg()
			m.startReading(m.readDetails)
			m.Update(readA)

			readB := newStartedMsg()
			m.startReading(m.readDetails)
			m.Update(readB)

			outcome(readA)
			m.Update(readA.AwaitRecord())

			assert.True(t, m.consuming)
			assert.False(t, m.noRecordsFound)
			assert.False(t, m.noRecordsAvailable)
			render := ansi.Strip(m.View(ktx, tests.Renderer))
			assert.NotContains(t, render, "broker gone")
			assert.NotContains(t, render, "Empty topic")
			assert.NotContains(t, render, "No records found")
		})
	}
}

func TestShowsReadingError(t *testing.T) {
	m := newReadingPage()
	ktx := tests.NewKontext()

	read := newStartedMsg()
	m.startReading(m.readDetails)
	m.Update(read)
	read.Err <- errors.New("broker gone")
	m.Update(read.AwaitRecord())

	assert.False(t, m.consuming)
	assert.Contains(t, ansi.Strip(m.View(ktx, tests.Renderer)), "broker gone")

	t.Run("and keeps showing it after regaining focus", func(t *testing.T) {
		m.Update(ui.RegainedFocusMsg{})
		assert.Contains(t, ansi.Strip(m.View(ktx, tests.Renderer)), "broker gone")
	})
}
