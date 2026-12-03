package main

import (
	"bufio"
	"encoding/json"
	"os"
	"testing"
	"time"
)

// testdata/session.jsonl is a real capture from this repo's own session on 2026-12-02,
// trimmed to the fields hookInput reads: reads, a Write, and an `ls` that exited 1.
type captured struct {
	Event   string    `json:"event"`
	Payload hookInput `json:"payload"`
}

func loadCapture(t *testing.T) []captured {
	t.Helper()
	f, err := os.Open("testdata/session.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []captured
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var c captured
		if err := json.Unmarshal(sc.Bytes(), &c); err != nil {
			t.Fatal(err)
		}
		out = append(out, c)
	}
	return out
}

func find(t *testing.T, evs []captured, event, tool string) hookInput {
	t.Helper()
	for _, c := range evs {
		if c.Event == event && c.Payload.ToolName == tool {
			return c.Payload
		}
	}
	t.Fatalf("no %s %s in the capture", event, tool)
	return hookInput{}
}

const later = 30 * time.Second // past every flash

func newTestHub(ids ...string) *hub {
	h := newHub(nil)
	for _, id := range ids {
		h.sessions[id] = &session{working: true, face: listening, last: time.Now()}
	}
	return h
}

func TestReplayCapture(t *testing.T) {
	evs := loadCapture(t)
	id := evs[0].Payload.SessionID
	h := newTestHub(id)
	var flashes []string
	for _, c := range evs {
		h.apply(c.Event, "claude-familiar", c.Payload, nil)
		if time.Now().Before(h.flashUntil) && (len(flashes) == 0 || flashes[len(flashes)-1] != h.flash) {
			flashes = append(flashes, h.flash)
		}
	}
	if len(flashes) != 1 || flashes[0] != "confusion" {
		t.Errorf("flashes = %v, want just [confusion] for the one failed ls", flashes)
	}
	s := h.sessions[id]
	// The capture is trimmed to hookInput's old fields, so its Bash calls carry no command
	// and read as plain reading.
	if !s.working || s.face != "curiosity" || s.edits != 1 || s.failures != 1 || s.streak != 0 {
		t.Errorf("session = %+v; want working, curiosity (last tool was Bash), 1 edit, 1 failure, streak reset", *s)
	}
	if got := h.expression(time.Now().Add(later)); got != "curiosity" {
		t.Errorf("after the flash: %s, want curiosity", got)
	}
}

func TestFailureStreakAndStop(t *testing.T) {
	evs := loadCapture(t)
	fail := find(t, evs, "PostToolUseFailure", "Bash")
	h := newTestHub(fail.SessionID)
	for _, want := range []string{"confusion", "confusion", "annoyance", "annoyance"} {
		h.apply("PostToolUseFailure", "", fail, nil)
		if h.flash != want {
			t.Errorf("flash = %s, want %s", h.flash, want)
		}
	}
	h.apply("Stop", "", hookInput{SessionID: fail.SessionID}, nil)
	if h.flash != "relief" || h.sessions[fail.SessionID].working {
		t.Errorf("Stop after 4 failures: flash %s, want relief and not working", h.flash)
	}
	if got := h.expression(time.Now().Add(later)); got != neutral {
		t.Errorf("idle: %s, want %s", got, neutral)
	}
}

func TestStopAfterEditIsPride(t *testing.T) {
	evs := loadCapture(t)
	write := find(t, evs, "PostToolUse", "Write")
	h := newTestHub(write.SessionID)
	h.apply("PostToolUse", "", write, nil)
	h.apply("Stop", "", hookInput{SessionID: write.SessionID}, nil)
	if h.flash != "pride" {
		t.Errorf("flash = %s, want pride", h.flash)
	}
}

// is_interrupt: true is not captured yet; the field and its false value are.
func TestInterruptEndsTheTurn(t *testing.T) {
	evs := loadCapture(t)
	fail := find(t, evs, "PostToolUseFailure", "Bash")
	fail.IsInterrupt = true
	h := newTestHub(fail.SessionID)
	h.apply("PostToolUseFailure", "", fail, nil)
	if h.flash != "surprise" || h.sessions[fail.SessionID].working {
		t.Errorf("interrupt: flash %s, want surprise and not working", h.flash)
	}
}

func TestWaitingBeatsOtherSessions(t *testing.T) {
	evs := loadCapture(t)
	write := find(t, evs, "PreToolUse", "Write")
	h := newTestHub("a", "b")
	h.apply("PermissionRequest", "", hookInput{SessionID: "a", ToolName: "Bash"}, nil)
	w := write
	w.SessionID = "b"
	h.apply("PreToolUse", "", w, nil)
	if got := h.expression(time.Now()); got != permit {
		t.Errorf("a waits on permission while b writes: %s, want %s", got, permit)
	}
	if len(h.current.Waiting) != 1 || h.current.Waiting[0].Session != "a" {
		t.Errorf("waiting = %+v, want only a", h.current.Waiting)
	}
	h.apply("PostToolUse", "", hookInput{SessionID: "a", ToolName: "Bash"}, nil)
	// a moved last, so its face (still the listening one) shows, not b's.
	if got := h.expression(time.Now()); got != listening {
		t.Errorf("a answered: %s, want a's %s", got, listening)
	}
}

// The prompt field is not captured yet: UserPromptSubmit has only been seen from outside.
func TestPromptFlash(t *testing.T) {
	h := newTestHub("a")
	for prompt, want := range map[string]string{
		"thanks, that works":                  "gratitude",
		"lol ok":                              "amusement",
		"Let's do the expression mapping now": "",
	} {
		h.flash, h.flashUntil = "", time.Time{}
		h.apply("UserPromptSubmit", "", hookInput{SessionID: "a", Prompt: prompt}, nil)
		if h.flash != want {
			t.Errorf("%q: flash %q, want %q", prompt, h.flash, want)
		}
		if h.sessions["a"].face != listening {
			t.Errorf("%q: face %s, want %s", prompt, h.sessions["a"].face, listening)
		}
	}
}

// Commands from a real claude-memory session on 2026-12-03 (first lines; heredoc bodies cut).
func TestBashFace(t *testing.T) {
	for _, c := range []struct{ cmd, want string }{
		{"gh issue view 29 -R mjnitz02/claude-hybrid-memory --comments", "curiosity"},
		{"cd ~/workspaces/claude-memory && sed -n 1,120p src/claude_hybrid_memory/storegit.py", "curiosity"},
		{"cd ~/workspaces/claude-memory && rg -n '\\.git\"' tests/test_storegit.py", "curiosity"},
		{"cd ~/workspaces/claude-memory && git status -sb | head -3 && gh pr view 30 --json headRefName", "curiosity"},
		{"cd ~/workspaces/claude-memory && uv run python - <<'EOF'\nfrom pathlib import Path\nuv run pytest", "optimism"},
		{"cd ~/workspaces/claude-memory && cat >> tests/test_install.py <<'EOF'", "optimism"},
		{"cd ~/workspaces/claude-memory && sed -i '' 's#(fx.store / \".git/index.lock\")#x#' tests/t.py", "optimism"},
		{"cd ~/workspaces/claude-memory && task check 2>&1 | tail -25", checking},
		{"cd ~/workspaces/claude-memory && uv run ruff check --fix tests -q; uv run ruff format tests -q", checking},
		{"cd ~/workspaces/claude-memory && GIT_CONFIG_GLOBAL=/dev/null uv run pytest -q tests/ 2>&1 | tail -3", checking},
		{"cd ~/workspaces/claude-memory && git log --oneline -1 && mem install 2>&1 | tail -30", "curiosity"},
		{"git push -u origin fix-git-dir", "excitement"},
	} {
		if got := bashFace(c.cmd); got != c.want {
			t.Errorf("bashFace(%q) = %s, want %s", c.cmd, got, c.want)
		}
	}
}

func TestQueuedPromptKeepsTheTurn(t *testing.T) {
	h := newTestHub("s")
	h.apply("PostToolUse", "p", hookInput{SessionID: "s", ToolName: "Edit"}, nil)
	h.apply("UserPromptSubmit", "p", hookInput{SessionID: "s", Prompt: "also do X"}, nil) // mid-turn
	h.apply("Stop", "p", hookInput{SessionID: "s"}, nil)
	if h.flash != "pride" {
		t.Errorf("Stop after an edit and a queued prompt flashed %s, want pride", h.flash)
	}
}
