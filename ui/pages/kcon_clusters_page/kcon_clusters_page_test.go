package kcon_clusters_page

import (
	"github.com/charmbracelet/x/ansi"
	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/pages/kcon_page"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
)

var (
	username = "john"
	pwd      = "doe"
)

func TestKConsPage(t *testing.T) {
	t.Run("List all available clusters", func(t *testing.T) {
		cluster := config.Cluster{
			Name:             "dev",
			Color:            styles.ColorRed,
			Active:           true,
			BootstrapServers: []string{"localhost:9092"},
			SASLConfig: config.SASLConfig{
				AuthMethod: config.AuthMethodNone,
			},
			SchemaRegistry: nil,
			TLSConfig:      config.TLSConfig{Enable: false},
			KafkaConnectClusters: []config.KafkaConnectConfig{
				{
					Name:     "s3-sink",
					Url:      "http://localhost:8083",
					Username: &username,
					Password: &pwd,
				},
			},
		}
		page, _ := New(&cluster, kcon_page.LoadKConPageMock)

		ktx := tests.NewKontext(tests.WithConfig(&config.Config{
			Clusters: []config.Cluster{
				cluster,
			},
		}))

		render := ansi.Strip(page.View(ktx, tests.Renderer))

		assert.Contains(t, render, "s3-sink")
	})

	t.Run("Enter loads Kafka Connect Connectors Page", func(t *testing.T) {
		cluster := config.Cluster{
			Name:             "dev",
			Color:            styles.ColorRed,
			Active:           true,
			BootstrapServers: []string{"localhost:9092"},
			SASLConfig: config.SASLConfig{
				AuthMethod: config.AuthMethodNone,
			},
			SchemaRegistry: nil,
			TLSConfig:      config.TLSConfig{Enable: false},
			KafkaConnectClusters: []config.KafkaConnectConfig{
				{
					Name:     "s3-sink",
					Url:      "http://localhost:8083",
					Username: &username,
					Password: &pwd,
				},
			},
		}
		page, _ := New(&cluster, kcon_page.LoadKConPageMock)

		ktx := tests.NewKontext(tests.WithConfig(&config.Config{
			Clusters: []config.Cluster{
				cluster,
			},
		}))

		page.View(ktx, tests.Renderer)
		cmd := page.Update(tests.Key(tea.KeyEnter))

		msg := cmd()
		assert.IsType(t, kcon_page.LoadKConPageMockCalled{}, msg)
		assert.Equal(t, config.KafkaConnectConfig{
			Name:     "s3-sink",
			Url:      "http://localhost:8083",
			Username: &username,
			Password: &pwd,
		}, msg.(kcon_page.LoadKConPageMockCalled).Config)
	})

}
