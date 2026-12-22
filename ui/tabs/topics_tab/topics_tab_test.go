package topics_tab

import (
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/serdes"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/pages/publish_page"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
)

func TestRecordsKeepArrivingWhileARecordIsViewed(t *testing.T) {
	ktx := tests.NewKontext()
	m, _ := New(ktx, kadmin.NewMockKadmin(), statusbar.New())
	topic := &kadmin.ListedTopic{Name: "orders", PartitionCount: 1}
	m.ToConsumePage(tabs.ConsumePageDetails{Topic: topic, ReadDetails: kadmin.NewDefaultReadDetails(topic)})
	now := time.Now()
	m.Update(kadmin.ConsumerRecordReceived{Records: []kadmin.ConsumerRecord{
		{Key: "first", Offset: 1, Timestamp: now, Payload: serdes.DesData{Value: "{}"}},
	}})
	m.View(ktx, tests.Renderer)

	record := kadmin.ConsumerRecord{Key: "first", Offset: 1, Timestamp: now}
	m.ToRecordDetailsPage(tabs.RecordDetailsPageDetails{Record: &record, Topic: topic})
	m.Update(kadmin.ConsumerRecordReceived{Records: []kadmin.ConsumerRecord{
		{Key: "second", Offset: 2, Timestamp: now.Add(time.Second), Payload: serdes.DesData{Value: "{}"}},
	}})

	m.ToCachedConsumptionPage()
	render := ansi.Strip(m.View(ktx, tests.Renderer))
	assert.Contains(t, render, "first")
	assert.Contains(t, render, "second")
}

func TestSearchMatchesAreMarkedInTheOpenedRecord(t *testing.T) {
	ktx := tests.NewKontext()
	m, _ := New(ktx, kadmin.NewMockKadmin(), statusbar.New())
	topic := &kadmin.ListedTopic{Name: "orders", PartitionCount: 1}
	details := kadmin.NewDefaultReadDetails(topic)
	details.Filter = &kadmin.Filter{Term: "failed"}
	m.ToConsumePage(tabs.ConsumePageDetails{Topic: topic, ReadDetails: details})
	m.Update(&kadmin.ReadingStartedMsg{})
	m.Update(kadmin.ConsumerRecordReceived{Records: []kadmin.ConsumerRecord{
		{Key: "first", Offset: 1, Timestamp: time.Now(), Payload: serdes.DesData{Value: `{"status":"FAILED"}`}},
	}})
	m.View(ktx, tests.Renderer)

	m.Update(tests.Key(tea.KeyEnter))
	render := m.View(ktx, tests.Renderer)

	assert.Contains(t, render, styles.Match.Render("FAILED"))
}

func TestBackFromPublishPage(t *testing.T) {
	topic := &kadmin.ListedTopic{Name: "orders", PartitionCount: 1}
	consuming := func() (*Model, *kontext.ProgramKtx) {
		ktx := tests.NewKontext()
		m, _ := New(ktx, kadmin.NewMockKadmin(), statusbar.New())
		m.ToConsumePage(tabs.ConsumePageDetails{Topic: topic, ReadDetails: kadmin.NewDefaultReadDetails(topic)})
		m.Update(kadmin.ConsumerRecordReceived{Records: []kadmin.ConsumerRecord{
			{Key: "first", Offset: 1, Timestamp: time.Now(), Payload: serdes.DesData{Value: "{}"}},
		}})
		m.View(ktx, tests.Renderer)
		return m, ktx
	}

	t.Run("to the topics page", func(t *testing.T) {
		m, _ := New(tests.NewKontext(), kadmin.NewMockKadmin(), statusbar.New())
		m.ToPublishPage(topic)

		m.BackFromPublishPage()

		assert.Same(t, m.topicsPage, m.active)
	})

	t.Run("to the records list, which kept receiving records", func(t *testing.T) {
		m, ktx := consuming()
		m.ToPublishPage(topic)
		assert.IsType(t, &publish_page.Model{}, m.active)

		m.Update(kadmin.ConsumerRecordReceived{Records: []kadmin.ConsumerRecord{
			{Key: "second", Offset: 2, Timestamp: time.Now(), Payload: serdes.DesData{Value: "{}"}},
		}})
		cmd := m.BackFromPublishPage()

		assert.Same(t, m.consumptionPage, m.active)
		assert.Equal(t, ui.RegainedFocusMsg{}, cmd(), "the page resumes its loading indicator")
		render := ansi.Strip(m.View(ktx, tests.Renderer))
		assert.Contains(t, render, "first")
		assert.Contains(t, render, "second")
	})

	t.Run("to the record details", func(t *testing.T) {
		m, _ := consuming()
		record := kadmin.ConsumerRecord{Key: "first", Offset: 1, Timestamp: time.Now()}
		m.ToRecordDetailsPage(tabs.RecordDetailsPageDetails{Record: &record, Topic: topic})
		details := m.active
		m.ToPublishPage(topic)

		m.BackFromPublishPage()

		assert.Same(t, details, m.active)
	})

	t.Run("to the topics page after the records list was left", func(t *testing.T) {
		m, _ := consuming()
		m.ToTopicsPage(false)
		m.ToPublishPage(topic)

		m.BackFromPublishPage()

		assert.Same(t, m.topicsPage, m.active)
	})
}
