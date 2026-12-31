package kcadmin

import (
	tea "charm.land/bubbletea/v2"
	"github.com/jonas-grgt/ktea/config"
)

type MockKcAdmin struct {
	listActiveConnectorsFunc func() tea.Msg
}

type ListActiveConnectorsCalledMsg struct{}

type ConnectorPauseCalledMsg struct {
	Name string
}

type ConnectorResumeCalledMsg struct {
	Name string
}

type ConnectorRestartCalledMsg struct {
	Name string
}

type TaskRestartCalledMsg struct {
	Name string
	Task int
}

type ReadConfigCalledMsg struct {
	Name string
}

type Option func(*MockKcAdmin)

type MockConnectorListingStartedMsg struct {
	Connectors Connectors
}

func (c *MockConnectorListingStartedMsg) AwaitCompletion() tea.Msg {
	return ConnectorsListedMsg{Connectors: c.Connectors}
}

func (m *MockKcAdmin) ListActiveConnectors() tea.Msg {
	if m.listActiveConnectorsFunc != nil {
		return m.listActiveConnectorsFunc()
	}
	return ListActiveConnectorsCalledMsg{}
}

func (m *MockKcAdmin) DeleteConnector(name string) tea.Msg {
	return nil
}

func (m *MockKcAdmin) ListVersion() tea.Msg {
	return nil
}

func (m *MockKcAdmin) Pause(name string) tea.Msg {
	return ConnectorPauseCalledMsg{name}
}

func (m *MockKcAdmin) Resume(name string) tea.Msg {
	return ConnectorResumeCalledMsg{name}
}

func (m *MockKcAdmin) RestartFailed(name string) tea.Msg {
	return ConnectorRestartCalledMsg{name}
}

func (m *MockKcAdmin) RestartTask(name string, task int) tea.Msg {
	return TaskRestartCalledMsg{name, task}
}

func (m *MockKcAdmin) ReadConfig(name string) tea.Msg {
	return ReadConfigCalledMsg{name}
}

type MockConnectionCheckedMsg struct {
	Config *config.KafkaConnectConfig
}

func CheckConn(c *config.KafkaConnectConfig) tea.Msg {
	return MockConnectionCheckedMsg{c}
}

func NewMockConnChecker() ConnChecker {
	return CheckConn
}

func WithListActiveConnectorsResponse(msg tea.Msg) Option {
	return func(m *MockKcAdmin) {
		m.listActiveConnectorsFunc = func() tea.Msg {
			return msg
		}
	}
}

func WithListActiveConnectorsFunc(f func() tea.Msg) Option {
	return func(m *MockKcAdmin) {
		m.listActiveConnectorsFunc = f
	}
}

func NewMock(options ...Option) *MockKcAdmin {
	admin := MockKcAdmin{}
	for _, option := range options {
		option(&admin)
	}
	return &admin
}
