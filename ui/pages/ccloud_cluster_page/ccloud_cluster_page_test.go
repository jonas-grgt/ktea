package ccloud_cluster_page

import (
	"errors"
	"fmt"
	"github.com/jonas-grgt/ktea/ccloud"
	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"os/exec"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeCLI answers Confluent CLI calls by the start of their arguments.
type fakeCLI struct {
	responses map[string]string
	errs      map[string]error
	calls     []string
}

func (f *fakeCLI) run(args ...string) ([]byte, error) {
	call := strings.Join(args, " ")
	f.calls = append(f.calls, call)
	for prefix, err := range f.errs {
		if strings.HasPrefix(call, prefix) {
			return nil, err
		}
	}
	for prefix, out := range f.responses {
		if strings.HasPrefix(call, prefix) {
			return []byte(out), nil
		}
	}
	return nil, fmt.Errorf("unexpected call: %s", call)
}

func newFake() *fakeCLI {
	return &fakeCLI{responses: map[string]string{
		"environment list": `[{"id": "env-1", "name": "dev"}, {"id": "env-2", "name": "prod", "is_current": true}]`,
		"kafka cluster list --environment env-2": `[{"id": "lkc-1", "name": "orders", "endpoint": "SASL_SSL://pkc-1.confluent.cloud:9092",
			"cloud": "aws", "region": "eu-central-1"}]`,
		"schema-registry cluster describe --environment env-2": `{"cluster": "lsrc-1", "endpoint_url": "https://psrc-1.confluent.cloud"}`,
		"api-key create --resource lkc-1":                      `{"api_key": "KAFKA-KEY", "api_secret": "KAFKA-SECRET"}`,
		"api-key create --resource lsrc-1":                     `{"api_key": "SR-KEY", "api_secret": "SR-SECRET"}`,
	}}
}

func newPage(fake *fakeCLI, clusters ...config.Cluster) (*Model, *kontext.ProgramKtx, *config.Config) {
	cfg := &config.Config{Clusters: clusters}
	config.NewInMemoryConfigIO(cfg)
	ktx := tests.NewKontext(tests.WithConfig(cfg))
	page, cmd := New(
		tabs.NewMockClustersTabNavigator(),
		ktx,
		ccloud.NewCLI(fake.run),
		func() *exec.Cmd { return exec.Command("true") },
		func() time.Time { return time.Date(2026, 11, 18, 14, 5, 7, 0, time.UTC) },
	)
	page.View(ktx, tests.Renderer)
	feed(page, cmd)
	return page, ktx, cfg
}

// feed runs cmd and passes the resulting messages back to the page, like the program does,
// returning the messages meant for others. Timer based messages (spinner, cursor blink) are dropped.
func feed(page *Model, cmd tea.Cmd) []tea.Msg {
	var others []tea.Msg
	for _, msg := range tests.ExecuteBatchCmd(cmd) {
		switch msg.(type) {
		case config.ClusterRegisteredMsg, tabs.ToClustersPageCalledMsg:
			others = append(others, msg)
			continue
		}
		name := fmt.Sprintf("%T", msg)
		if strings.Contains(name, "Tick") || strings.Contains(name, "blink") || strings.Contains(name, "exec") {
			continue
		}
		others = append(others, feed(page, page.Update(msg))...)
	}
	return others
}

func enter(page *Model) []tea.Msg {
	return feed(page, page.Update(tests.Key(tea.KeyEnter)))
}

func render(page *Model, ktx *kontext.ProgramKtx) string {
	return ansi.Strip(page.View(ktx, tests.Renderer))
}

// borderWidth is the width of the bottom border line.
func borderWidth(render string) int {
	for _, line := range strings.Split(render, "\n") {
		if strings.HasPrefix(line, "╰") {
			return ansi.StringWidth(strings.TrimRight(line, " "))
		}
	}
	return 0
}

func TestCCloudClusterPage(t *testing.T) {
	t.Run("adds a cluster", func(t *testing.T) {
		fake := newFake()
		page, ktx, cfg := newPage(fake, config.Cluster{Name: "local", Active: true})

		// environment, the current one is preselected
		assert.Contains(t, render(page, ktx), "Environment")
		assert.Contains(t, render(page, ktx), "> prod (env-2)")
		enter(page)

		// the only Kafka cluster is chosen, name, color and Schema Registry are asked one at a time
		assert.Contains(t, render(page, ktx), "Name in ktea")
		enter(page)
		assert.Contains(t, render(page, ktx), "Color")
		enter(page)
		assert.Contains(t, render(page, ktx), "Configure Schema Registry lsrc-1?")
		assert.Contains(t, render(page, ktx), "Skip")
		enter(page)

		r := render(page, ktx)
		assert.Contains(t, r, "Create API key(s) and save the cluster")
		assert.Contains(t, r, "Continue")
		assert.Contains(t, r, `API key "ktea 2026-11-18 14:05:07" for Kafka cluster lkc-1`)
		assert.Contains(t, r, `API key "ktea 2026-11-18 14:05:07" for Schema Registry lsrc-1`)
		assert.Contains(t, r, `Adds the cluster "orders"`)
		assert.NotContains(t, strings.Join(fake.calls, "\n"), "api-key create", "no keys before confirming")

		msgs := enter(page)

		cluster := cfg.FindClusterByName("orders")
		require.NotNil(t, cluster)
		assert.Equal(t, []string{"pkc-1.confluent.cloud:9092"}, cluster.BootstrapServers)
		assert.Equal(t, "KAFKA-KEY", cluster.SASLConfig.Username)
		assert.Equal(t, "SR-KEY", cluster.SchemaRegistry.Username)
		assert.True(t, cfg.FindClusterByName("local").Active)
		assert.Contains(t, msgs, config.ClusterRegisteredMsg{Cluster: cluster})
		assert.Contains(t, render(page, ktx), `Cluster "orders" saved.`)
		assert.Contains(t, render(page, ktx), "can take a minute or two to become active")
	})

	t.Run("offers to log in when listing the environments fails", func(t *testing.T) {
		fake := newFake()
		fake.errs = map[string]error{"environment list": errors.New("session expired")}
		page, ktx, _ := newPage(fake)

		r := render(page, ktx)
		assert.Contains(t, r, "Log in to Confluent Cloud")
		assert.Contains(t, r, "session expired")
		assert.Contains(t, r, "Continue")
		assert.Contains(t, r, "Stop")
		assert.NotContains(t, r, "Yes")

		t.Run("and lists them again after logging in", func(t *testing.T) {
			fake.errs = nil
			feed(page, page.Update(loggedInMsg{}))

			assert.Contains(t, render(page, ktx), "> prod (env-2)")
		})
	})

	t.Run("asks to log in again when logging in fails", func(t *testing.T) {
		fake := newFake()
		fake.errs = map[string]error{"environment list": errors.New("session expired")}
		page, ktx, _ := newPage(fake)

		feed(page, page.Update(loggedInMsg{errors.New("Error: incorrect email or password")}))

		r := render(page, ktx)
		assert.Contains(t, r, "Confluent login failed")
		assert.Contains(t, r, "Error: incorrect email or password")
		assert.Contains(t, r, "Try again")
		assert.Contains(t, r, "Go back")
	})

	t.Run("the border keeps the full width without a form", func(t *testing.T) {
		fake := newFake()
		fake.errs = map[string]error{"environment list": errors.New("session expired")}
		page, ktx, _ := newPage(fake)
		withForm := render(page, ktx)

		feed(page, page.Update(loggedInMsg{}))

		r := render(page, ktx)
		require.Contains(t, r, "Press <ESC> to go back.")
		assert.Equal(t, borderWidth(withForm), borderWidth(r))
	})

	t.Run("fails when listing the environments fails after logging in", func(t *testing.T) {
		fake := newFake()
		fake.errs = map[string]error{"environment list": errors.New("session expired")}
		page, ktx, _ := newPage(fake)

		feed(page, page.Update(loggedInMsg{}))

		r := render(page, ktx)
		assert.Contains(t, r, "Unable to list Confluent Cloud environments")
		assert.NotContains(t, r, "Log in to Confluent Cloud")
	})

	t.Run("declining to log in goes back", func(t *testing.T) {
		fake := newFake()
		fake.errs = map[string]error{"environment list": errors.New("session expired")}
		page, _, _ := newPage(fake)

		page.Update(tests.Key(tea.KeyLeft)) // select Stop
		msgs := enter(page)

		assert.Contains(t, msgs, tabs.ToClustersPageCalledMsg{})
	})

	t.Run("does not save the cluster when the kafka api key can not be created", func(t *testing.T) {
		fake := newFake()
		fake.errs = map[string]error{"api-key create --resource lkc-1": errors.New("forbidden")}
		page, ktx, cfg := newPage(fake)
		for range 5 {
			enter(page)
		}

		assert.Empty(t, cfg.Clusters)
		r := render(page, ktx)
		assert.Contains(t, r, "Unable to create API key")
		assert.Contains(t, r, "forbidden")
	})

	t.Run("esc goes back", func(t *testing.T) {
		page, _, _ := newPage(newFake())

		cmd := page.Update(tests.Key(tea.KeyEsc))

		assert.Equal(t, tabs.ToClustersPageCalledMsg{}, cmd())
	})
}

func TestBackKeyFollowsTheKeyBindings(t *testing.T) {
	t.Cleanup(keymap.Reset)
	require.NoError(t, keymap.Apply(map[string][]string{"ccloud.back": {"ctrl+b"}}))
	page, _, _ := newPage(newFake())

	assert.Contains(t, page.Shortcuts(), statusbar.Shortcut{Name: "Go Back", Keybinding: "C-b"})
	assert.Equal(t, tabs.ToClustersPageCalledMsg{}, page.Update(tests.Ctrl('b'))())
}
