package statusbar_test

import (
	"github.com/charmbracelet/x/ansi"
	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type TestProvider struct {
}

func (t TestProvider) Shortcuts() []statusbar.Shortcut {
	return []statusbar.Shortcut{
		{
			Name:       "Open",
			Keybinding: "C-o",
		},
	}
}

func (t TestProvider) Title() string {
	return "test provider"
}

func TestStatusbar(t *testing.T) {
	t.Run("do not show shortcuts by default", func(t *testing.T) {
		sb := statusbar.New()
		sb.SetProvider(TestProvider{})

		render := ansi.Strip(sb.View(tests.NewKontext(
			tests.WithWindowWidth(30),
			tests.WithConfig(&config.Config{
				Clusters: []config.Cluster{},
				ConfigIO: nil,
			})), tests.Renderer))

		assert.Contains(t, render, "\n  test provider  \ue0b4           \ue0b4\n")
	})

	t.Run("exposes global and provider shortcuts", func(t *testing.T) {
		sb := statusbar.New()
		sb.SetProvider(TestProvider{})

		assert.Equal(t, []statusbar.Shortcut{
			{Name: "Switch Tabs", Keybinding: "C-←/h/C-→/l"},
			{Name: "Open", Keybinding: "C-o"},
		}, sb.Shortcuts())
		assert.Equal(t, "test provider", sb.Title())

		render := ansi.Strip(sb.View(tests.NewKontext(
			tests.WithWindowWidth(30),
			tests.WithConfig(&config.Config{})), tests.Renderer))
		assert.NotContains(t, render, "Open")
	})

	t.Run("with active cluster", func(t *testing.T) {
		sb := statusbar.New()
		sb.SetProvider(TestProvider{})

		render := ansi.Strip(sb.View(tests.NewKontext(
			tests.WithWindowWidth(30),
			tests.WithConfig(&config.Config{
				Clusters: []config.Cluster{
					{
						Name:             "prd",
						Color:            styles.ColorRed,
						Active:           false,
						BootstrapServers: nil,
						SASLConfig: config.SASLConfig{
							AuthMethod: config.AuthMethodNone,
						},
						SchemaRegistry:       nil,
						TLSConfig:            config.TLSConfig{Enable: false},
						KafkaConnectClusters: nil,
					},
					{
						Name:             "dev",
						Color:            styles.ColorGreen,
						Active:           true,
						BootstrapServers: nil,
						SASLConfig: config.SASLConfig{
							AuthMethod: config.AuthMethodNone,
						},
						SchemaRegistry:       nil,
						TLSConfig:            config.TLSConfig{Enable: false},
						KafkaConnectClusters: nil,
					},
				},
				ConfigIO: nil,
			})), tests.Renderer))

		assert.Contains(t, render, "dev")
		assert.NotContains(t, render, "prd")
	})

	t.Run("plain fonts", func(t *testing.T) {
		sb := statusbar.New()
		sb.SetProvider(TestProvider{})

		render := ansi.Strip(sb.View(tests.NewKontext(
			tests.WithWindowWidth(30),
			tests.WithConfig(&config.Config{
				PlainFonts: true,
				Clusters:   []config.Cluster{},
				ConfigIO:   nil,
			})), tests.Renderer))

		assert.NotContains(t, render, "\uE0B4")
		assert.NotContains(t, render, "\uE0B0")
		assert.NotContains(t, render, "\uE0B6")
	})
}

func TestStatusbarWarnsAboutAKeyMapThatWasNotApplied(t *testing.T) {
	t.Cleanup(keymap.Reset)
	path := filepath.Join(t.TempDir(), "key-map.yaml")
	require.NoError(t, os.WriteFile(path, []byte("records.nope: [x]\n"), 0o600))
	require.Error(t, keymap.LoadFile(path))

	sb := statusbar.New()
	sb.SetProvider(TestProvider{})
	ktx := tests.NewKontext(tests.WithWindowWidth(120), tests.WithConfig(&config.Config{}))
	render := ansi.Strip(sb.View(ktx, tests.Renderer))

	assert.Contains(t, render, "key-map.yaml not applied, see Settings › Key Bindings")

	keymap.Reset()
	render = ansi.Strip(sb.View(ktx, tests.Renderer))
	assert.NotContains(t, render, "key-map.yaml")
}
