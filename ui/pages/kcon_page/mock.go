package kcon_page

import (
	tea "charm.land/bubbletea/v2"
	"github.com/jonas-grgt/ktea/config"
)

type LoadKConPageMockCalled struct {
	Config config.KafkaConnectConfig
}

func LoadKConPageMock(c config.KafkaConnectConfig) tea.Cmd {
	return func() tea.Msg {
		return LoadKConPageMockCalled{c}
	}
}
