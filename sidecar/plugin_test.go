package main

import (
	"encoding/json"
	"os"
	"testing"
)

// The plugin's own files agree with each other and with hook.sh. `claude plugin validate .`
// is not run here, so CI needs no Claude CLI; run it by hand when these files change.

func loadJSON(t *testing.T, path string, v any) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

func TestPluginAndMarketplaceNameTheSamePlugin(t *testing.T) {
	var plugin struct{ Name, Description, Version string }
	var market struct {
		Name    string
		Plugins []struct{ Name, Source, Description, Version string }
	}
	loadJSON(t, "../.claude-plugin/plugin.json", &plugin)
	loadJSON(t, "../.claude-plugin/marketplace.json", &market)
	if len(market.Plugins) != 1 {
		t.Fatalf("marketplace lists %d plugins, want 1", len(market.Plugins))
	}
	p := market.Plugins[0]
	if plugin.Name != "familiar" || market.Name != plugin.Name || p.Name != plugin.Name {
		t.Errorf("names: plugin %q, marketplace %q, entry %q", plugin.Name, market.Name, p.Name)
	}
	if p.Source != "./" || p.Description != plugin.Description {
		t.Errorf("entry source %q, or its description differs from plugin.json", p.Source)
	}
	// No version: every commit on main is a release, as in claude-hybrid-memory.
	if plugin.Version != "" || p.Version != "" {
		t.Error("a version pins installs to it; leave it out")
	}
}

// Each event runs hook.sh with its own name. A copy-paste slip here would make the server
// see one event under another's name on every machine, with no error anywhere.
func TestHooksJSONForwardsEachEventUnderItsOwnName(t *testing.T) {
	type hook struct {
		Type, Command string
		Timeout       int
	}
	var doc struct {
		Hooks map[string][]struct {
			Matcher string
			Hooks   []hook
		}
	}
	loadJSON(t, "../hooks/hooks.json", &doc)
	if len(doc.Hooks) == 0 {
		t.Fatal("no hooks")
	}
	for event, groups := range doc.Hooks {
		if len(groups) != 1 || len(groups[0].Hooks) != 1 || groups[0].Matcher != "" {
			t.Errorf("%s: want one group, one hook, no matcher", event)
			continue
		}
		h := groups[0].Hooks[0]
		want := `"${CLAUDE_PLUGIN_ROOT}/sidecar/hook.sh" ` + event
		if h.Type != "command" || h.Command != want {
			t.Errorf("%s: command %q, want %q", event, h.Command, want)
		}
		// These fire on every tool call in every session, avatar on or not.
		if h.Timeout != 2 {
			t.Errorf("%s: timeout %d, want 2", event, h.Timeout)
		}
	}
	for _, e := range []string{"SessionStart", "SessionEnd", "PreToolUse", "PostToolUse", "Stop"} {
		if _, ok := doc.Hooks[e]; !ok {
			t.Errorf("%s is not hooked", e)
		}
	}
}

func TestPluginScriptsAreExecutable(t *testing.T) {
	for _, p := range []string{"../bin/familiar", "avatar.sh", "hook.sh"} {
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm()&0o111 == 0 {
			t.Errorf("%s is not executable", p)
		}
	}
	// agents/ and commands/ would load as plugin components.
	for _, p := range []string{"../agents", "../commands"} {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("%s exists and would load as part of the plugin", p)
		}
	}
}
