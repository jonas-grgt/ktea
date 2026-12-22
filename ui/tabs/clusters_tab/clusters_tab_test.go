package clusters_tab

import (
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/sradmin"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/pages/add_cluster_page"
	"github.com/jonas-grgt/ktea/ui/pages/ccloud_cluster_page"
	"github.com/jonas-grgt/ktea/ui/pages/clusters_page"
	"github.com/jonas-grgt/ktea/ui/pages/create_cluster_page"
	"os/exec"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
)

// withConfluentCLI pretends the Confluent CLI is installed or not.
func withConfluentCLI(t *testing.T, installed bool) {
	orig := lookPath
	t.Cleanup(func() { lookPath = orig })
	lookPath = func(string) (string, error) {
		if installed {
			return "/usr/local/bin/confluent", nil
		}
		return "", exec.ErrNotFound
	}
}

// enter presses enter and feeds the resulting form messages back until another page opens.
// The commands of the new page are not run, the confluent cloud page would run the CLI.
func enter(tab *Model) {
	page := tab.active
	cmd := tab.Update(tests.Key(tea.KeyEnter))
	for i := 0; i < 3 && cmd != nil && tab.active == page; i++ {
		cmd = tab.Update(cmd())
	}
}

func TestAddCluster(t *testing.T) {
	withConfluentCLI(t, true)
	noClusters := func() *kontext.ProgramKtx {
		return tests.NewKontext(tests.WithConfig(&config.Config{Clusters: []config.Cluster{}}))
	}

	t.Run("without clusters asks how to add the first one", func(t *testing.T) {
		ktx := noClusters()
		tab, _ := New(ktx, kadmin.MockConnChecker, sradmin.MockConnChecker, statusbar.New())

		render := ansi.Strip(tab.View(ktx, tests.Renderer))

		assert.Contains(t, render, "How do you want to add the cluster?")
		assert.Contains(t, render, "Manually")
		assert.Contains(t, render, "Confluent Cloud")
	})

	t.Run("manually opens the create cluster form", func(t *testing.T) {
		ktx := noClusters()
		tab, _ := New(ktx, kadmin.MockConnChecker, sradmin.MockConnChecker, statusbar.New())
		tab.View(ktx, tests.Renderer)

		enter(tab)

		assert.IsType(t, &create_cluster_page.Model{}, tab.active)
	})

	t.Run("confluent cloud opens the confluent cloud page", func(t *testing.T) {
		ktx := noClusters()
		tab, _ := New(ktx, kadmin.MockConnChecker, sradmin.MockConnChecker, statusbar.New())
		tab.View(ktx, tests.Renderer)

		tab.Update(tests.Key(tea.KeyDown))
		enter(tab)

		assert.IsType(t, &ccloud_cluster_page.Model{}, tab.active)
	})

	t.Run("esc on the create cluster form goes back to choosing without clusters", func(t *testing.T) {
		ktx := noClusters()
		tab, _ := New(ktx, kadmin.MockConnChecker, sradmin.MockConnChecker, statusbar.New())
		tab.View(ktx, tests.Renderer)
		enter(tab)

		tab.Update(tests.Key(tea.KeyEsc))

		assert.IsType(t, &add_cluster_page.Model{}, tab.active)
	})

	t.Run("c-n on the clusters page asks how to add the cluster", func(t *testing.T) {
		ktx := tests.NewKontext(tests.WithConfig(&config.Config{Clusters: []config.Cluster{{
			Name:             "prd",
			Active:           true,
			BootstrapServers: []string{"localhost:9092"},
		}}}))
		tab, _ := New(ktx, kadmin.MockConnChecker, sradmin.MockConnChecker, statusbar.New())
		tab.View(ktx, tests.Renderer)

		tab.Update(tests.Ctrl('n'))

		render := ansi.Strip(tab.View(ktx, tests.Renderer))
		assert.Contains(t, render, "How do you want to add the cluster?")
		assert.Contains(t, render, "> Manually", "c-n is not passed on to the select")
	})

	t.Run("without the confluent CLI c-n opens the create cluster form", func(t *testing.T) {
		withConfluentCLI(t, false)
		ktx := tests.NewKontext(tests.WithConfig(&config.Config{Clusters: []config.Cluster{{
			Name:             "prd",
			Active:           true,
			BootstrapServers: []string{"localhost:9092"},
		}}}))
		tab, _ := New(ktx, kadmin.MockConnChecker, sradmin.MockConnChecker, statusbar.New())
		tab.View(ktx, tests.Renderer)

		tab.Update(tests.Ctrl('n'))

		assert.IsType(t, &create_cluster_page.Model{}, tab.active)
	})
}

func TestClustersTab(t *testing.T) {
	withConfluentCLI(t, false)
	ktx := tests.NewKontext()
	t.Run("When no cluster exists, open create new form", func(t *testing.T) {
		// given
		clustersTab, _ := New(ktx, kadmin.MockConnChecker, sradmin.MockConnChecker, statusbar.New())

		// when
		render := ansi.Strip(clustersTab.View(ktx, tests.Renderer))

		// then
		assert.Contains(t, render, "┃ Name")
	})

	t.Run("List clusters page", func(t *testing.T) {
		t.Run("opens when at least one env exists", func(t *testing.T) {
			// given
			programKtx := tests.NewKontext(tests.WithConfig(&config.Config{
				Clusters: []config.Cluster{
					{
						Name:             "prd",
						Color:            "#808080",
						Active:           true,
						BootstrapServers: []string{"localhost:9092"},
						SASLConfig: config.SASLConfig{
							AuthMethod: config.AuthMethodNone,
						},
					},
				},
			}))
			var clustersTab, _ = New(programKtx, kadmin.MockConnChecker, sradmin.MockConnChecker, statusbar.New())

			// when
			render := ansi.Strip(clustersTab.View(programKtx, tests.Renderer))

			// then
			assert.Contains(t, render, "prd")
		})

		t.Run("indicates active cluster in list", func(t *testing.T) {
			// given

			programKtx := tests.NewKontext(tests.WithConfig(
				&config.Config{
					Clusters: []config.Cluster{
						{
							Name:             "prd",
							Color:            styles.ColorRed,
							Active:           false,
							BootstrapServers: []string{"localhost:9092"},
							SASLConfig: config.SASLConfig{
								AuthMethod: config.AuthMethodNone,
							},
						},
						{
							Name:             "tst",
							Color:            styles.ColorGreen,
							Active:           true,
							BootstrapServers: []string{"localhost:9092"},
							SASLConfig: config.SASLConfig{
								AuthMethod: config.AuthMethodNone,
							},
						},
						{
							Name:             "uat",
							Color:            styles.ColorBlue,
							Active:           false,
							BootstrapServers: []string{"localhost:9092"},
							SASLConfig: config.SASLConfig{
								AuthMethod: config.AuthMethodNone,
							},
						},
					},
				}))
			var clustersTab, _ = New(programKtx, kadmin.MockConnChecker, sradmin.MockConnChecker, statusbar.New())

			// when
			render := ansi.Strip(clustersTab.View(programKtx, tests.Renderer))

			// then
			assert.Regexp(t, "X\\W+tst", render)
			assert.Regexp(t, "│\\W+prd", render)
			assert.Regexp(t, "│\\W+uat", render)
			assert.NotRegexp(t, "X\\W+prd", render)
			assert.NotRegexp(t, "X\\W+uat", render)
		})

		t.Run("enter starts a connectivity check for the selected cluster", func(t *testing.T) {
			// given
			programKtx := tests.NewKontext(
				tests.WithConfig(
					&config.Config{
						ConfigIO: &config.InMemoryConfigIO{},
						Clusters: []config.Cluster{
							{
								Name:             "prd",
								Color:            styles.ColorRed,
								Active:           true,
								BootstrapServers: []string{"localhost:9092"},
								SASLConfig: config.SASLConfig{
									AuthMethod: config.AuthMethodNone,
								},
							},
							{
								Name:             "tst",
								Color:            styles.ColorGreen,
								Active:           false,
								BootstrapServers: []string{"localhost:9092"},
								SASLConfig: config.SASLConfig{
									AuthMethod: config.AuthMethodNone,
								},
							},
							{
								Name:             "uat",
								Color:            styles.ColorBlue,
								Active:           false,
								BootstrapServers: []string{"localhost:9092"},
								SASLConfig: config.SASLConfig{
									AuthMethod: config.AuthMethodNone,
								},
							},
						},
					},
				),
			)
			var clustersTab, _ = New(programKtx, kadmin.MockConnChecker, sradmin.MockConnChecker, statusbar.New())
			// and table has been initialized
			clustersTab.View(programKtx, tests.Renderer)

			// when
			clustersTab.Update(tests.Key(tea.KeyDown))
			cmds := clustersTab.Update(tests.Key(tea.KeyEnter))
			msgs := executeBatchCmd(cmds)
			assert.NotNil(t, msgs)

			// then the connectivity check has been started
			assert.IsType(t, kadmin.MockConnectionCheckedMsg{}, msgs[0])

			t.Run("and shows a spinner", func(t *testing.T) {
				clustersTab.Update(kadmin.ConnCheckStartedMsg{
					Cluster: &config.Cluster{
						Name: "tst",
					},
				})

				rendered := ansi.Strip(clustersTab.View(programKtx, tests.Renderer))

				assert.Contains(t, rendered, "Checking connectivity to tst")
			})

			t.Run("and shows failure msg upon connectivity error", func(t *testing.T) {
				clustersTab.Update(kadmin.ConnCheckErrMsg{
					Err: fmt.Errorf("kafka: client has run out of available brokers to talk to: EOF"),
				})

				rendered := ansi.Strip(clustersTab.View(programKtx, tests.Renderer))

				assert.Contains(t, rendered, "Connection check failed: kafka: client has run out of available brokers to talk to: EOF")
			})

			t.Run("and shows success msg upon connection ", func(t *testing.T) {
				clustersTab.Update(kadmin.ConnCheckSucceededMsg{})

				rendered := ansi.Strip(clustersTab.View(programKtx, tests.Renderer))

				assert.Contains(t, rendered, "Connection check succeeded, switching cluster")
			})

			t.Run("and activated is indicated", func(t *testing.T) {
				programKtx.Config().SwitchCluster("tst")
				clustersTab.Update(clusters_page.ClusterSwitchedMsg{
					Cluster: &config.Cluster{
						Name: "tst",
					},
				})

				rendered := ansi.Strip(clustersTab.View(programKtx, tests.Renderer))

				assert.Regexp(t, "X\\W+tst", rendered)
				assert.Regexp(t, "│\\W+prd", rendered)
				assert.Regexp(t, "│\\W+uat", rendered)
				assert.NotRegexp(t, "X\\W+prd", rendered)
			})

			t.Run("Activated cluster is selected", func(t *testing.T) {
				assert.Equal(t, "tst",
					*(clustersTab.active.(*clusters_page.Model)).SelectedCluster())
			})
		})
	})

	t.Run("Delete cluster", func(t *testing.T) {
		cfg := config.New(&config.InMemoryConfigIO{})
		cfg.RegisterCluster(config.RegistrationDetails{
			Name:       "prd",
			Color:      styles.ColorRed,
			Host:       "localhost:9092",
			AuthMethod: config.AuthMethodNone,
		})
		cfg.RegisterCluster(config.RegistrationDetails{
			Name:       "tst",
			Color:      styles.ColorRed,
			Host:       "localhost:9093",
			AuthMethod: config.AuthMethodNone,
		})
		cfg.RegisterCluster(config.RegistrationDetails{
			Name:       "uat",
			Color:      styles.ColorRed,
			Host:       "localhost:9093",
			AuthMethod: config.AuthMethodNone,
		})
		programKtx := tests.NewKontext(tests.WithConfig(cfg))

		t.Run("/ raises search prompt", func(t *testing.T) {
			// given
			var clustersTab, _ = New(programKtx, kadmin.MockConnChecker, sradmin.MockConnChecker, statusbar.New())
			// and table has been initialized
			render := ansi.Strip(clustersTab.View(programKtx, tests.Renderer))

			// when
			clustersTab.Update(tests.Key('/'))

			// then
			render = ansi.Strip(clustersTab.View(programKtx, tests.Renderer))
			assert.Contains(t, render, "┃ >")
		})

		t.Run("F2 raises delete confirmation", func(t *testing.T) {
			// given
			var clustersTab, _ = New(programKtx, kadmin.MockConnChecker, sradmin.MockConnChecker, statusbar.New())
			// and table has been initialized
			render := ansi.Strip(clustersTab.View(programKtx, tests.Renderer))

			// when
			clustersTab.Update(tests.Key(tea.KeyDown))
			clustersTab.Update(tests.Key(tea.KeyF2))

			// then
			render = ansi.Strip(clustersTab.View(programKtx, tests.Renderer))
			assert.Regexp(t, "Delete Cluster\\W+tst will be deleted permanently\\W+Delete!\\W+Cancel.", render)
		})

		t.Run("esc cancels raised delete confirmation", func(t *testing.T) {
			// given
			var clustersTab, _ = New(programKtx, kadmin.MockConnChecker, sradmin.MockConnChecker, statusbar.New())
			// and table has been initialized
			render := ansi.Strip(clustersTab.View(programKtx, tests.Renderer))
			// and delete confirmation has been raised
			clustersTab.Update(tests.Key(tea.KeyDown))
			clustersTab.Update(tests.Key(tea.KeyF2))
			render = ansi.Strip(clustersTab.View(programKtx, tests.Renderer))
			assert.Contains(t, render, "tst will be deleted permanently")

			// when
			clustersTab.Update(tests.Key(tea.KeyEsc))

			// then
			render = ansi.Strip(clustersTab.View(programKtx, tests.Renderer))
			assert.NotContains(t, render, "tst will be deleted permanently")
		})

		t.Run("enter deletes cluster", func(t *testing.T) {
			// given
			var clustersTab, _ = New(programKtx, kadmin.MockConnChecker, sradmin.MockConnChecker, statusbar.New())
			// and table has been initialized
			render := ansi.Strip(clustersTab.View(programKtx, tests.Renderer))

			// when
			clustersTab.Update(tests.Key(tea.KeyDown))
			clustersTab.Update(tests.Key(tea.KeyF2))
			clustersTab.Update(tests.Key('d'))
			cmds := clustersTab.Update(tests.Key(tea.KeyEnter))
			msgs := executeBatchCmd(cmds)
			for _, msg := range msgs {
				clustersTab.Update(msg)
			}

			// then
			render = ansi.Strip(clustersTab.View(programKtx, tests.Renderer))
			assert.NotContains(t, render, "tst")
		})

		t.Run("unable to delete active cluster", func(t *testing.T) {
			// given
			cfg := config.New(&config.InMemoryConfigIO{})
			cfg.RegisterCluster(config.RegistrationDetails{
				Name:       "prd",
				Color:      styles.ColorRed,
				Host:       "localhost:9092",
				AuthMethod: config.AuthMethodNone,
			})
			cfg.RegisterCluster(config.RegistrationDetails{
				Name:       "tst",
				Color:      styles.ColorRed,
				Host:       "localhost:9093",
				AuthMethod: config.AuthMethodNone,
			})
			cfg.RegisterCluster(config.RegistrationDetails{
				Name:       "uat",
				Color:      styles.ColorRed,
				Host:       "localhost:9093",
				AuthMethod: config.AuthMethodNone,
			})
			programKtx := tests.NewKontext(tests.WithConfig(cfg))
			// and
			var clustersTab, _ = New(programKtx, kadmin.MockConnChecker, sradmin.MockConnChecker, statusbar.New())
			// and table has been initialized
			render := ansi.Strip(clustersTab.View(programKtx, tests.Renderer))

			// when
			cmds := clustersTab.Update(tests.Key(tea.KeyF2))
			msgs := executeBatchCmd(cmds)
			for _, msg := range msgs {
				clustersTab.Update(msg)
			}

			// then the error is shown instead of asking to confirm
			render = ansi.Strip(clustersTab.View(programKtx, tests.Renderer))
			assert.Contains(t, render, "Unable to delete: active cluster")
			assert.NotContains(t, render, "will be deleted permanently")
			assert.Len(t, cfg.Clusters, 3)
		})
	})

	t.Run("Edit cluster", func(t *testing.T) {
		cfg := config.New(&config.InMemoryConfigIO{})
		cfg.RegisterCluster(config.RegistrationDetails{
			Name:       "prd",
			Color:      styles.ColorRed,
			Host:       "localhost:9092",
			AuthMethod: config.AuthMethodSASLPlaintext,
			TLSConfig: config.TLSConfig{
				Enable: true,
			},
			NewName:              nil,
			Username:             "John",
			Password:             "Doe",
			SchemaRegistry:       nil,
			KafkaConnectClusters: nil,
		})
		cfg.RegisterCluster(config.RegistrationDetails{
			Name:       "tst",
			Color:      styles.ColorRed,
			Host:       "localhost:9093",
			AuthMethod: config.AuthMethodNone,
		})
		cfg.RegisterCluster(config.RegistrationDetails{
			Name:       "uat",
			Color:      styles.ColorRed,
			Host:       "localhost:9093",
			AuthMethod: config.AuthMethodNone,
		})
		programKtx := tests.NewKontext(tests.WithConfig(cfg))

		t.Run("c-e opens edit page", func(t *testing.T) {
			// given
			stsBar := statusbar.New()
			var clustersTab, _ = New(programKtx, kadmin.MockConnChecker, sradmin.MockConnChecker, stsBar)
			// and table has been initialized
			clustersTab.View(programKtx, tests.Renderer)

			// when
			clustersTab.Update(tests.Ctrl('e'))

			// then
			render := ansi.Strip(clustersTab.View(programKtx, tests.Renderer))
			assert.Contains(t, render, "> prd")
			assert.Contains(t, render, "> localhost:9092")
			assert.Contains(t, render, "> TLS")

			t.Run("updates shortcuts", func(t *testing.T) {
				assert.Contains(t, stsBar.Shortcuts(), statusbar.Shortcut{Name: "Prev. Field", Keybinding: "s-tab"})
			})

			t.Run("c-e on edit page does nothing", func(t *testing.T) {
				cmd := clustersTab.Update(tests.Ctrl('e'))

				tests.ExecuteBatchCmd(cmd)

				render := ansi.Strip(clustersTab.View(programKtx, tests.Renderer))
				assert.Contains(t, render, "> prd")
			})

			t.Run("c-n on edit page does nothing", func(t *testing.T) {
				cmd := clustersTab.Update(tests.Ctrl('n'))

				tests.ExecuteBatchCmd(cmd)

				render := ansi.Strip(clustersTab.View(programKtx, tests.Renderer))
				assert.Contains(t, render, "> prd")
			})
		})
	})

	t.Run("esc does not go back when there are no clusters", func(t *testing.T) {
		// given
		programKtx := tests.NewKontext(tests.WithConfig(&config.Config{
			Clusters: []config.Cluster{},
		}))
		var clustersTab, _ = New(programKtx, kadmin.MockConnChecker, sradmin.MockConnChecker, statusbar.New())
		clustersTab.View(programKtx, tests.Renderer)

		// when
		clustersTab.Update(tests.Key(tea.KeyEsc))

		// then
		render := ansi.Strip(clustersTab.View(programKtx, tests.Renderer))
		assert.Contains(t, render, "┃ Name")
	})
}

func executeBatchCmd(cmd tea.Cmd) []tea.Msg {
	var msgs []tea.Msg
	if cmd == nil {
		return msgs
	}

	msg := cmd()
	if msg == nil {
		return msgs
	}

	// If the message is a batch, process its commands
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, subCmd := range batch {
			if subCmd != nil {
				msgs = append(msgs, executeBatchCmd(subCmd)...)
			}
		}
		return msgs
	}

	// Otherwise, it's a normal message
	msgs = append(msgs, msg)
	return msgs
}
