package topics_tab

import (
	"context"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/clipper"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/pages"
	"github.com/jonas-grgt/ktea/ui/pages/configs_page"
	"github.com/jonas-grgt/ktea/ui/pages/consume_page"
	"github.com/jonas-grgt/ktea/ui/pages/create_topic_page"
	"github.com/jonas-grgt/ktea/ui/pages/publish_page"
	"github.com/jonas-grgt/ktea/ui/pages/record_details_page"
	"github.com/jonas-grgt/ktea/ui/pages/topics_page"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"reflect"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"charm.land/log/v2"
)

type Model struct {
	active            pages.Page
	topicsPage        *topics_page.Model
	statusbar         *statusbar.Model
	ka                kadmin.Kadmin
	ktx               *kontext.ProgramKtx
	consumptionPage   pages.Page
	recordDetailsPage pages.Page
	// publishOrigin is the page the publish page was opened from
	publishOrigin pages.Page
	ctx           context.Context
}

func (m *Model) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	var views []string
	if m.statusbar != nil {
		views = append(views, m.statusbar.View(ktx, renderer))
	}

	views = append(views, m.active.View(ktx, renderer))

	return ui.JoinVertical(lipgloss.Top, views...)
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {

	log.Debug("Received Update", "msg", reflect.TypeOf(msg))

	// Make sure the topic listing is explicitly captured and
	// properly propagated in the case when the topics page
	// isn't focused anymore.
	switch msg.(type) {
	case kadmin.TopicListingStartedMsg, kadmin.TopicsListedMsg, kadmin.TopicListedErrorMsg:
		m.statusbar.SetProvider(m.active)
		return m.topicsPage.Update(msg)
	}

	// records keep being read while a record is viewed
	if m.consumptionPage != nil && m.active != m.consumptionPage {
		switch msg.(type) {
		case kadmin.ConsumerRecordReceived, kadmin.ConsumptionEndedMsg, kadmin.EmptyTopicMsg, kadmin.NoRecordsFound, kadmin.ReadingErrorMsg:
			return m.consumptionPage.Update(msg)
		}
	}

	cmd := m.active.Update(msg)

	// always recreate the statusbar in case the active page might have changed
	m.statusbar.SetProvider(m.active)

	return cmd
}

// ReadInBackground passes the records being read to the records page while another tab is viewed.
// Unlike Update it leaves the statusbar alone, which then belongs to that tab.
func (m *Model) ReadInBackground(msg tea.Msg) tea.Cmd {
	if m.consumptionPage == nil {
		return nil
	}
	return m.consumptionPage.Update(msg)
}

func (m *Model) ToTopicsPage(refresh bool) tea.Cmd {
	m.active = m.topicsPage
	if refresh {
		return m.topicsPage.Refresh()
	}
	return nil
}

func (m *Model) ToCreateTopicPage() tea.Cmd {
	m.active = create_topic_page.New(m.ka, m)
	return nil
}

func (m *Model) ToTopicConfigPage(topic string) tea.Cmd {
	page, cmd := configs_page.New(m.ka, m.ka, topic, m)
	m.active = page
	return cmd
}

func (m *Model) ToPublishPage(topic *kadmin.ListedTopic) tea.Cmd {
	m.publishOrigin = m.active
	m.active = publish_page.New(m.ka, topic, m)
	return nil
}

func (m *Model) BackFromPublishPage() tea.Cmd {
	origin := m.publishOrigin
	m.publishOrigin = nil
	switch {
	case origin == nil:
	case origin == m.consumptionPage:
		return m.ToCachedConsumptionPage()
	case origin == m.recordDetailsPage:
		m.active = m.recordDetailsPage
		return nil
	}
	return m.ToTopicsPage(false)
}

func (m *Model) ToConsumePage(msg tabs.ConsumePageDetails) tea.Cmd {
	var cmd tea.Cmd
	m.active, cmd = consume_page.New(
		m.ktx.Config(),
		m.ka,
		m.ktx.ProtoDecoders(),
		msg.ReadDetails,
		msg.Topic,
		msg.OpenSearch,
		m,
	)
	if page, ok := m.active.(*consume_page.Model); ok {
		page.SetTransformer(m.ktx.Transformer(), msg.ReadDetails.TopicName)
	}
	m.consumptionPage = m.active
	return cmd
}

func (m *Model) ToCachedConsumptionPage() tea.Cmd {
	m.active = m.consumptionPage
	// lets the page resume its loading indicator while it was not receiving msgs
	return ui.PublishMsg(ui.RegainedFocusMsg{})
}

func (m *Model) ToRecordDetailsPage(d tabs.RecordDetailsPageDetails) tea.Cmd {
	page := record_details_page.New(d.Record, d.Topic, d.Records, d.Index, clipper.New(), m.ktx, m)
	page.MarkMatches(d.Filter)
	m.active = page
	m.recordDetailsPage = m.active
	return nil
}

func New(ktx *kontext.ProgramKtx, ka kadmin.Kadmin, stsBar *statusbar.Model) (*Model, tea.Cmd) {
	var cmd tea.Cmd

	model := &Model{}
	model.ka = ka
	model.ktx = ktx
	model.statusbar = stsBar
	model.statusbar.SetProvider(model.active)

	listTopicView, cmd := topics_page.New(
		ka,
		model,
	)
	model.active = listTopicView
	model.topicsPage = listTopicView

	return model, cmd
}
