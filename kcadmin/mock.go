package kcadmin

import (
	tea "charm.land/bubbletea/v2"
	"github.com/jonas-grgt/ktea/config"
)

type MockKcAdmin struct {
	listActiveConnectorsFunc func() tea.Msg
	checkConfigFunc          func(config string) ([]ConfigProblem, error)
	applyConfigFunc          func(name, base, config string) error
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

type ConnectorStopCalledMsg struct {
	Name string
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

func (m *MockKcAdmin) Stop(name string) tea.Msg {
	return ConnectorStopCalledMsg{name}
}

func (m *MockKcAdmin) ReadConfig(name string) tea.Msg {
	return ReadConfigCalledMsg{name}
}

func (m *MockKcAdmin) CheckConfig(config string) ([]ConfigProblem, error) {
	if m.checkConfigFunc != nil {
		return m.checkConfigFunc(config)
	}
	return nil, nil
}

func (m *MockKcAdmin) ApplyConfig(name, base, config string) error {
	if m.applyConfigFunc != nil {
		return m.applyConfigFunc(name, base, config)
	}
	return nil
}

func WithCheckConfigFunc(f func(config string) ([]ConfigProblem, error)) Option {
	return func(m *MockKcAdmin) { m.checkConfigFunc = f }
}

func WithApplyConfigFunc(f func(name, base, config string) error) Option {
	return func(m *MockKcAdmin) { m.applyConfigFunc = f }
}

func (m *MockKcAdmin) ReadOffsets(name string) (string, error) {
	return `{"offsets": []}`, nil
}

func (m *MockKcAdmin) ChangeOffsets(name, changes string) (string, error) {
	return "", nil
}

func (m *MockKcAdmin) SetState(name string, state State) error {
	return nil
}

func (m *MockKcAdmin) ListPlugins() ([]Plugin, error) {
	return nil, nil
}

func (m *MockKcAdmin) ConfigTemplate(class, version string) (string, error) {
	return "{}", nil
}

func (m *MockKcAdmin) CloneTemplate(name string) (string, error) {
	return "{}", nil
}

func (m *MockKcAdmin) CreateConnector(config string) error {
	return nil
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
