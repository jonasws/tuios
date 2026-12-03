package tuie2e

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

const displayAgentSession = "herdr-display"

type herdrJSONLog struct {
	b strings.Builder
}

func (l *herdrJSONLog) add(step string, v any) {
	raw, _ := json.MarshalIndent(v, "", "  ")
	fmt.Fprintf(&l.b, "## %s\n%s\n\n", step, raw)
}

func shellOctal(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		fmt.Fprintf(&b, "\\%03o", s[i])
	}
	return b.String()
}

func herdrTitledPane(t *testing.T, base, name, title string) string {
	t.Helper()
	if out, err := tuiosCLI(t, base, "new-window", name, "-s", displayAgentSession, "--no-focus"); err != nil {
		t.Fatalf("new-window %s: %v\n%s", name, err, out)
	}
	cmd := "printf '\\033]2;" + shellOctal(title) + "\\007'; sleep 600\n"
	if out, err := tuiosCLI(t, base, "send-text", "-s", displayAgentSession, "-w", name, cmd); err != nil {
		t.Fatalf("send-text: %v\n%s", err, out)
	}
	return herdrPaneByLabel(t, base, name)["pane_id"].(string)
}

func herdrWaitPane(t *testing.T, base, pane, why string, log *herdrJSONLog, ok func(map[string]any) bool) {
	t.Helper()
	var got map[string]any
	for deadline := time.Now().Add(uiTimeout); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if got = herdrCall(t, base, "pane.get", map[string]any{"pane_id": pane})["pane"].(map[string]any); ok(got) {
			log.add("pane.get: "+why, got)
			return
		}
	}
	raw, _ := json.Marshal(got)
	t.Fatalf("%s: pane.get never showed it:\n%s", why, raw)
}

func herdrWaitAgent(t *testing.T, base, pane, why string, log *herdrJSONLog, ok func(map[string]any) bool) {
	t.Helper()
	var list []any
	for deadline := time.Now().Add(uiTimeout); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		list, _ = herdrCall(t, base, "agent.list", map[string]any{})["agents"].([]any)
		for _, a := range list {
			if m := a.(map[string]any); m["pane_id"] == pane && ok(m) {
				log.add("agent.list: "+why, m)
				return
			}
		}
	}
	raw, _ := json.Marshal(list)
	t.Fatalf("%s: agent.list never showed it:\n%s", why, raw)
}

// TestHerdrDisplayAgent holds pane and agent info on the herdr socket to the
// two fields herdr plugins label an agent by, display_agent and
// terminal_title_stripped:
//
//   - A pane that sets its title with OSC 2 to a braille spinner, a space and
//     "fix flaky test" shows the title as it is under terminal_title, and
//     "fix flaky test" under terminal_title_stripped, on pane.get and on
//     agent.list. A title that starts with a symbol herdr does not take for a
//     spinner comes back whole.
//   - pane.report_metadata with display_agent "Planner" shows display_agent on
//     pane.get and agent.list, and clear_display_agent then removes the field.
//
// The JSON each step read is saved as herdr-display-agent.
//
// Negative controls (e2e/tui/NEGATIVE_CONTROLS.md), each one call site cut:
//   - the herdrMetaText call for display_agent cut from herdrMetadata: fails
//     at "display_agent Planner on the pane: pane.get never showed it", with
//     no display_agent in the pane.
//   - the TerminalTitleStripped line cut from herdrPaneRecord: fails at "the
//     spinner title stripped on the pane: pane.get never showed it", with no
//     terminal_title_stripped in the pane.
//   - the TerminalTitleStripped and DisplayAgent copy cut from
//     herdrAgentFromPane: fails at "the spinner title stripped on the agent:
//     agent.list never showed it".
func TestHerdrDisplayAgent(t *testing.T) {
	base := t.TempDir()
	killDaemon(t, base)
	if out, err := tuiosCLI(t, base, "new", displayAgentSession, "--detach"); err != nil {
		t.Fatalf("create session: %v\n%s", err, out)
	}
	log := &herdrJSONLog{}
	const spinner, star = "\u280b fix flaky test", "\u2605 prod"

	pane := herdrTitledPane(t, base, "spin", spinner)
	herdrCall(t, base, "pane.report_agent", map[string]any{"pane_id": pane, "source": "e2e-agent", "agent": "claude", "state": "working"})
	herdrWaitPane(t, base, pane, "the spinner title stripped on the pane", log, func(p map[string]any) bool {
		return p["terminal_title"] == spinner && p["terminal_title_stripped"] == "fix flaky test"
	})
	herdrWaitAgent(t, base, pane, "the spinner title stripped on the agent", log, func(a map[string]any) bool {
		return a["terminal_title"] == spinner && a["terminal_title_stripped"] == "fix flaky test"
	})

	other := herdrTitledPane(t, base, "star", star)
	herdrWaitPane(t, base, other, "a title led by an unknown symbol kept whole", log, func(p map[string]any) bool {
		return p["terminal_title"] == star && p["terminal_title_stripped"] == star
	})

	herdrCall(t, base, "pane.report_metadata", map[string]any{"pane_id": pane, "source": "e2e", "seq": 1, "display_agent": "Planner"})
	herdrWaitPane(t, base, pane, "display_agent Planner on the pane", log, func(p map[string]any) bool {
		return p["display_agent"] == "Planner"
	})
	herdrWaitAgent(t, base, pane, "display_agent Planner on the agent", log, func(a map[string]any) bool {
		return a["display_agent"] == "Planner"
	})

	herdrCall(t, base, "pane.report_metadata", map[string]any{"pane_id": pane, "source": "e2e", "seq": 2, "clear_display_agent": true})
	herdrWaitPane(t, base, pane, "clear_display_agent removes it from the pane", log, func(p map[string]any) bool {
		_, has := p["display_agent"]
		return !has
	})
	herdrWaitAgent(t, base, pane, "clear_display_agent removes it from the agent", log, func(a map[string]any) bool {
		_, has := a["display_agent"]
		return !has
	})
	saveText(t, "herdr-display-agent", log.b.String())
}
