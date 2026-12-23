package kadmin

import (
	"context"
	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/lagmon"
	"github.com/jonas-grgt/ktea/serdes"
	"github.com/jonas-grgt/ktea/sradmin"

	tea "charm.land/bubbletea/v2"
)

type MockKadmin struct{}

type MockConnectionCheckedMsg struct {
	Cluster *config.Cluster
}

type ListTopicsCalledMsg struct{}

func MockConnChecker(cluster *config.Cluster) tea.Msg {
	return MockConnectionCheckedMsg{Cluster: cluster}
}

func (m MockKadmin) CreateTopic(tcd TopicCreationDetails) tea.Msg {
	return nil
}

func (m MockKadmin) DeleteTopic(topic string) tea.Msg {
	return nil
}

func (m MockKadmin) ListTopics() tea.Msg {
	return ListTopicsCalledMsg{}
}

func (m MockKadmin) PublishRecord(p *ProducerRecord) PublicationStartedMsg {
	return PublicationStartedMsg{}
}

func (m MockKadmin) PublishBatch(records []*ProducerRecord) error {
	return nil
}

func (m MockKadmin) ReadRecords(ctx context.Context, rd ReadDetails) tea.Msg {
	return ReadingStartedMsg{}
}

func (m MockKadmin) FetchLag(ctx context.Context, group, topic string) (lagmon.Lag, error) {
	return lagmon.Lag{}, nil
}

func (m MockKadmin) ListOffsets(group string) tea.Msg {
	return nil
}

func (m MockKadmin) ListCGroups() tea.Msg {
	return nil
}

func (m MockKadmin) DeleteCGroup(name string) tea.Msg {
	return nil
}

func (m MockKadmin) InspectGroup(group string) tea.Msg {
	return nil
}

func (m MockKadmin) PlanOffsetReset(group string, topics []string, strategy ResetStrategy) tea.Msg {
	return nil
}

func (m MockKadmin) ApplyOffsetReset(plan ResetPlan) tea.Msg {
	return nil
}

func (m MockKadmin) UpdateConfig(t TopicConfigToUpdate) tea.Msg {
	return nil
}

func (m MockKadmin) ListConfigs(topic string) tea.Msg {
	return nil
}

func (m MockKadmin) Close() error { return nil }

func (m MockKadmin) SetSra(sra sradmin.Client) {
}

func (m MockKadmin) SetProtoDecoders(decoders *serdes.ProtobufDecoders) {
}

func (m MockKadmin) SetTransformer(transformer Transformer) {
}

func (m MockKadmin) GetClusterConfig() tea.Msg {
	return nil
}

func (m MockKadmin) GetBrokerConfig(brokerID int32) tea.Msg {
	return nil
}

func NewMockKadminInstantiator() Instantiator {
	return func(cluster *config.Cluster) (Kadmin, error) {
		return &MockKadmin{}, nil
	}
}

func NewMockKadmin() Kadmin {
	return &MockKadmin{}
}
