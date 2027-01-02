// Package connect tells how a change of a Kafka Connect connector ended, for the pages that make one.
package connect

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/jonas-grgt/ktea/kcadmin"
	"github.com/jonas-grgt/ktea/ui/components/banner"
)

const (
	// FollowTimeout is how long the tasks are followed after a change.
	FollowTimeout = 10 * time.Second
	// FollowSteadyPolls is how many listings in a row the tasks have to be up, their restart can take a moment to begin.
	FollowSteadyPolls = 8
)

// Outcome is how a change ended.
type Outcome struct {
	Level banner.Level
	Title string
	// Details are shown below the title, the config when empty
	Details string
}

// Started tells how the connector does after it was done, such as "Applied" or "Created".
func Started(done string, status kcadmin.ConnectorStatus) Outcome {
	if status.Connector.State == "FAILED" {
		return Outcome{banner.Failure, done + ", but the connector failed", status.Connector.Trace}
	}
	running, failed, trace := 0, 0, ""
	for _, t := range status.Tasks {
		switch t.State {
		case "RUNNING":
			running++
		case "FAILED":
			failed++
			if trace == "" {
				trace = fmt.Sprintf("Task %d:\n%s", t.ID, t.Trace)
			}
		}
	}
	tasks := fmt.Sprintf("%d/%d tasks running", running, len(status.Tasks))
	switch {
	case failed > 0:
		return Outcome{banner.Failure, fmt.Sprintf("%s, but %s failed", done, Count(failed, "task")), trace}
	case status.Connector.State == "":
		return Outcome{banner.Warning, done + ", but Connect does not tell its state yet", ""}
	case status.Connector.State != "RUNNING":
		return Outcome{banner.Warning, done + ", the connector is " + status.Connector.State, ""}
	case len(status.Tasks) == 0:
		return Outcome{banner.Warning, done + ", but there are no tasks yet", ""}
	case running < len(status.Tasks):
		return Outcome{banner.Warning, fmt.Sprintf("%s, %s after %s", done, tasks, FollowTimeout), ""}
	default:
		return Outcome{banner.Success, done + ", " + tasks, ""}
	}
}

// Refused lists what Connect found wrong with a config that therefore was not done, such as "Not applied".
func Refused(notDone string, problems []kcadmin.ConfigProblem) Outcome {
	var details []string
	for _, p := range problems {
		details = append(details, p.Setting+"\n    "+p.Message)
	}
	return Outcome{banner.Failure, fmt.Sprintf("%s, Connect found %s", notDone, Count(len(problems), "problem")),
		strings.Join(details, "\n\n")}
}

// Listed shows connectors on the connectors page.
func Listed(connectors *kcadmin.Connectors) tea.Cmd {
	if connectors == nil {
		return nil
	}
	return func() tea.Msg { return kcadmin.ConnectorsListedMsg{Connectors: *connectors} }
}

// Count is a number of things, such as "2 tasks".
func Count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
