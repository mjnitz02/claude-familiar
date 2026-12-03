// Sidecar: shows the Claude avatar in a browser page and changes its expression
// as Claude Code hooks report events.
//
// Start it through avatar.sh, from inside a Claude Code session: that starts the
// server if needed and attaches the session. Only attached sessions move the
// avatar; hook events from every other session are dropped. The server exits when
// its last session detaches (avatar.sh off, SessionEnd, or the claude process
// disappearing), or if nothing attaches within -grace of starting.
//
// Flags: -addr 0.0.0.0:7777 to let the iPad on the LAN open it; -capture file.jsonl
// to log the raw hook payloads of attached sessions.
//
// Hooks POST their stdin JSON to /hook?event=<HookEventName> (see hook.sh). The
// page listens on /events (Server-Sent Events) and picks a random image for the
// expression it is told to show.
package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

//go:embed page.html
var page []byte

const neutral = "neutral"

// ---- The mapping. Tune expressions here; the rest of the file is plumbing. ----

// Working faces, by the tool a session is using. A tool not listed keeps the face it had.
var toolFaces = map[string]string{
	"Read": "curiosity", "Grep": "curiosity", "Glob": "curiosity", "LSP": "curiosity",
	"WebFetch": "curiosity", "WebSearch": "curiosity", "ToolSearch": "curiosity",
	"Edit": "optimism", "Write": "optimism", "NotebookEdit": "optimism",
	"Agent": "excitement",
}

const (
	listening = "curiosity"   // the user just sent a prompt
	asking    = "caring"      // AskUserQuestion, or a Notification
	planning  = "pride"       // ExitPlanMode: a plan waits for approval
	permit    = "nervousness" // a permission prompt
	checking  = "nervousness" // tests, lint or a build are running
	passed    = "approval"    // ...and they passed
)

// Bash is most of a session's tool calls, so it gets a face by what the command does.
// Matched against the command's first line (a heredoc body is ignored) after any leading
// `cd … &&`. First match wins. A command that matches nothing is reading: curiosity.
var bashFaces = []struct {
	re   *regexp.Regexp
	face string
}{
	{regexp.MustCompile(`\b(git (commit|push|merge|tag)|gh (pr (create|merge)|release create))\b`), "excitement"},
	{regexp.MustCompile(`\b(pytest|go (test|vet|build)|vitest|jest|ruff|eslint|swift (test|build)|xcodebuild|(task|make) (check|test)|npm (run )?(test|check|build))\b`), checking},
	{regexp.MustCompile(`<<|\bsed -i\b|\btee\b`), "optimism"}, // writes a file, like Edit
}

var leadingCd = regexp.MustCompile(`^\s*cd\s+[^;&|]*(&&|;)\s*`)

// bashFace is the working face for one Bash command.
func bashFace(command string) string {
	line, _, _ := strings.Cut(command, "\n")
	line = leadingCd.ReplaceAllString(line, "")
	for _, b := range bashFaces {
		if b.re.MatchString(line) {
			return b.face
		}
	}
	return "curiosity"
}

// Words in the user's prompt that get a quick reaction before she starts work. First match wins.
var promptFlashes = []struct {
	re   *regexp.Regexp
	face string
}{
	{regexp.MustCompile(`(?i)\b(thanks|thank you|thx|ty)\b`), "gratitude"},
	{regexp.MustCompile(`(?i)\b(lol|lmao|haha+)\b`), "amusement"},
	{regexp.MustCompile(`(?i)\b(sorry|my bad)\b`), "caring"},
	{regexp.MustCompile(`(?i)\b(nice|great|perfect|awesome|amazing)\b`), "pride"},
	{regexp.MustCompile(`(?i)\b(wtf|ugh|damn|oops)\b`), "nervousness"},
}

// react updates one session for one hook event and returns a flash: a face shown for
// hold, after which the display falls back to whatever the sessions' state says.
func (s *session) react(event string, in hookInput) (flash string, hold time.Duration) {
	switch event {
	case "SessionStart":
		s.working = false
	case "UserPromptSubmit":
		if !s.working { // a prompt queued mid-turn doesn't start a new turn
			s.edits, s.failures, s.streak = 0, 0, 0
		}
		s.working, s.face = true, listening
		for _, p := range promptFlashes {
			if p.re.MatchString(in.Prompt) {
				return p.face, 2500 * time.Millisecond
			}
		}
	case "PreToolUse":
		s.working = true
		if f, ok := toolFaces[in.ToolName]; ok {
			s.face = f
		} else if in.ToolName == "Bash" {
			s.face = bashFace(in.ToolInput.Command)
		}
		switch in.ToolName {
		case "AskUserQuestion":
			s.block("has a question", asking)
		case "ExitPlanMode":
			s.block("has a plan for you", planning)
		}
	case "PostToolUse":
		s.streak = 0
		switch in.ToolName {
		case "Edit", "Write", "NotebookEdit":
			s.edits++
		case "Bash":
			if bashFace(in.ToolInput.Command) == checking {
				return passed, 2 * time.Second
			}
		}
	case "PostToolUseFailure":
		// A failed Bash command (`ls` of a missing path) lands here; an rg with no match
		// does not, it comes back as PostToolUse. Still common enough to keep mild.
		if in.IsInterrupt { // Esc: the turn is over, and no Stop follows
			s.working = false
			return "surprise", 2500 * time.Millisecond
		}
		s.failures++
		s.streak++
		if s.streak >= 3 {
			return "annoyance", 3 * time.Second
		}
		return "confusion", 2 * time.Second
	case "PermissionRequest":
		s.block("wants permission: "+in.ToolName, permit)
	case "PermissionDenied": // auto mode turned a call down
		return "embarrassment", 3 * time.Second
	case "Notification":
		msg := in.Message
		if msg == "" {
			msg = "needs your attention"
		}
		s.block(msg, asking)
	case "Stop":
		s.working = false
		switch {
		case s.failures >= 3:
			return "relief", 6 * time.Second
		case s.edits > 0:
			return "pride", 6 * time.Second
		}
		return "joy", 6 * time.Second
	case "StopFailure": // the turn died on an API error
		s.working = false
		return "sadness", 8 * time.Second
	}
	return "", 0
}

// ---- Plumbing ----

// hookInput holds the few fields read from a hook's stdin JSON.
type hookInput struct {
	SessionID   string `json:"session_id"`
	Cwd         string `json:"cwd"`
	ToolName    string `json:"tool_name"`
	Message     string `json:"message"`
	Prompt      string `json:"prompt"`
	IsInterrupt bool   `json:"is_interrupt"`
	ToolInput   struct {
		Command string `json:"command"`
	} `json:"tool_input"`
}

// session is one attached Claude Code session.
type session struct {
	pid      int // the claude process; 0 = unknown, not watched
	project  string
	working  bool      // inside a turn
	face     string    // the working face, from the last tool
	waiting  string    // badge text while blocked on the user; "" otherwise
	waitFace string    // the face while waiting
	edits    int       // files edited this turn
	failures int       // tool failures this turn
	streak   int       // tool failures in a row
	last     time.Time // last event; the most recent session sets the working face
}

func (s *session) block(text, face string) { s.waiting, s.waitFace = text, face }

// waiter is a session that is blocked on the user.
type waiter struct {
	Session string `json:"session"`
	Project string `json:"project"`
	Text    string `json:"text"`
}

// state is what the page renders. It is sent whole on every change.
type state struct {
	Expression string   `json:"expression"`
	Event      string   `json:"event"`
	Tool       string   `json:"tool,omitempty"`
	Sessions   int      `json:"sessions"`
	Waiting    []waiter `json:"waiting"`
}

type hub struct {
	mu         sync.Mutex
	sessions   map[string]*session
	flash      string
	flashUntil time.Time
	event      string // last event and tool, for ?debug
	tool       string
	current    state
	clients    map[chan state]struct{}
	captureW   io.Writer
}

func newHub(capture io.Writer) *hub {
	return &hub{
		sessions: map[string]*session{},
		event:    "start",
		current:  state{Expression: neutral, Event: "start", Waiting: []waiter{}},
		clients:  map[chan state]struct{}{},
		captureW: capture,
	}
}

func (h *hub) attach(id string, pid int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if s := h.sessions[id]; s != nil {
		s.pid = pid
	} else {
		// avatar.sh runs from inside a turn, so a new session starts out working.
		h.sessions[id] = &session{pid: pid, working: true, face: listening, last: time.Now()}
	}
	log.Printf("attached %s (pid %d); %d session(s)", id, pid, len(h.sessions))
	h.setFlash("joy", 3*time.Second) // hello
	h.event, h.tool = "attach", ""
	h.render()
}

func (h *hub) detach(id, why string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.detachLocked(id, why)
}

// detachLocked must be called with h.mu held. Detaching the last session exits.
func (h *hub) detachLocked(id, why string) {
	if _, ok := h.sessions[id]; !ok {
		return
	}
	delete(h.sessions, id)
	log.Printf("detached %s (%s); %d left", id, why, len(h.sessions))
	if len(h.sessions) == 0 {
		log.Print("no sessions attached; exiting")
		os.Exit(0)
	}
	h.render()
}

// watchPIDs detaches sessions whose claude process is gone, which covers crashes
// and kills where SessionEnd never fires.
func (h *hub) watchPIDs(every time.Duration) {
	for range time.Tick(every) {
		h.mu.Lock()
		for id, s := range h.sessions {
			if s.pid > 0 && errors.Is(syscall.Kill(s.pid, 0), syscall.ESRCH) {
				h.detachLocked(id, "process gone")
			}
		}
		h.mu.Unlock()
	}
}

// apply records one hook event from an attached session and broadcasts the new state.
func (h *hub) apply(event, project string, in hookInput, raw []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.sessions[in.SessionID]
	if s == nil {
		return
	}
	h.capture(event, raw)
	if event == "SessionEnd" {
		h.detachLocked(in.SessionID, "session ended")
		return
	}
	switch {
	case project != "":
		s.project = project
	case s.project == "":
		s.project = filepath.Base(in.Cwd)
	}
	s.last = time.Now()
	s.waiting = "" // any event from a session means its earlier block was resolved
	if flash, hold := s.react(event, in); flash != "" {
		h.setFlash(flash, hold)
	}
	h.event, h.tool = event, in.ToolName
	h.render()
}

// setFlash must be called with h.mu held.
func (h *hub) setFlash(face string, hold time.Duration) {
	h.flash, h.flashUntil = face, time.Now().Add(hold)
	time.AfterFunc(hold, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.render() // a newer flash is still unexpired, so rendering again is harmless
	})
}

// expression picks what to show: a session waiting on the user, then a flash, then the
// working face of the most recently active session, then neutral.
func (h *hub) expression(now time.Time) string {
	var waiting, working *session
	for _, s := range h.sessions {
		if s.waiting != "" && (waiting == nil || s.last.After(waiting.last)) {
			waiting = s
		}
		if s.working && (working == nil || s.last.After(working.last)) {
			working = s
		}
	}
	switch {
	case waiting != nil:
		return waiting.waitFace
	case now.Before(h.flashUntil):
		return h.flash
	case working != nil:
		return working.face
	}
	return neutral
}

// render must be called with h.mu held. It sends the full state to every page.
func (h *hub) render() {
	s := state{Expression: h.expression(time.Now()), Event: h.event, Tool: h.tool, Sessions: len(h.sessions)}
	s.Waiting = []waiter{}
	for id, ss := range h.sessions {
		if ss.waiting != "" {
			s.Waiting = append(s.Waiting, waiter{id, ss.project, ss.waiting})
		}
	}
	sort.Slice(s.Waiting, func(i, j int) bool { return s.Waiting[i].Project < s.Waiting[j].Project })
	h.current = s
	for c := range h.clients {
		select {
		case c <- s:
		default: // a stuck page misses an update; the next one carries the full state
		}
	}
}

// capture must be called with h.mu held.
func (h *hub) capture(event string, raw []byte) {
	if h.captureW == nil {
		return
	}
	var payload any = string(raw)
	if json.Valid(raw) {
		payload = json.RawMessage(raw)
	}
	line, _ := json.Marshal(map[string]any{"at": time.Now().Format(time.RFC3339Nano), "event": event, "payload": payload})
	fmt.Fprintf(h.captureW, "%s\n", line)
}

func (h *hub) serveHook(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	var in hookInput
	_ = json.Unmarshal(body, &in) // a bad payload has no session, so apply drops it
	q := r.URL.Query()
	h.apply(q.Get("event"), q.Get("project"), in, body)
	w.WriteHeader(http.StatusNoContent)
}

func (h *hub) serveAttach(w http.ResponseWriter, r *http.Request) {
	session := r.URL.Query().Get("session")
	if session == "" {
		http.Error(w, "session required", http.StatusBadRequest)
		return
	}
	pid, _ := strconv.Atoi(r.URL.Query().Get("pid"))
	h.attach(session, pid)
	w.WriteHeader(http.StatusNoContent)
}

func (h *hub) serveDetach(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNoContent)
	if f, ok := w.(http.Flusher); ok {
		f.Flush() // answer before a last-session detach exits the process
	}
	h.detach(r.URL.Query().Get("session"), "detached")
}

func (h *hub) serveEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")

	c := make(chan state, 16)
	h.mu.Lock()
	h.clients[c] = struct{}{}
	cur := h.current
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.clients, c)
		h.mu.Unlock()
	}()

	send := func(s state) {
		data, _ := json.Marshal(s)
		fmt.Fprintf(w, "data: %s\n\n", data)
		flusher.Flush()
	}
	send(cur)

	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case s := <-c:
			send(s)
		case <-ping.C:
			fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

// manifest is set -> outfit -> expression -> image URLs. A set is one character, such as
// "female" or "male", read from <assets>/set_<name>/<outfit>/<expression>/*.webp.
type manifest map[string]map[string]map[string][]string

func scan(dir string) (manifest, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "set_*", "*", "*", "*.webp"))
	if err != nil {
		return nil, err
	}
	out := manifest{}
	for _, p := range paths {
		rel, _ := filepath.Rel(dir, p)
		parts := strings.Split(filepath.ToSlash(rel), "/")
		set, outfit, expr := strings.TrimPrefix(parts[0], "set_"), parts[1], parts[2]
		if out[set] == nil {
			out[set] = map[string]map[string][]string{}
		}
		if out[set][outfit] == nil {
			out[set][outfit] = map[string][]string{}
		}
		out[set][outfit][expr] = append(out[set][outfit][expr], "/images/"+filepath.ToSlash(rel))
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no images under %s/set_<name>/<outfit>/<expression>/*.webp", dir)
	}
	return out, nil
}

func main() {
	addr := flag.String("addr", "127.0.0.1:7777", "listen address")
	assets := flag.String("assets", "sidecar/assets", "image sets: set_<name>/<outfit>/<expression>/*.webp (build-assets.mjs makes them)")
	capture := flag.String("capture", "", "append attached sessions' raw hook payloads to this JSONL file")
	grace := flag.Duration("grace", 30*time.Second, "exit if no session attaches within this long of starting")
	flag.Parse()

	sets, err := scan(*assets)
	if err != nil {
		log.Fatal(err)
	}
	manifestJSON, _ := json.Marshal(sets)

	var captureW io.Writer
	if *capture != "" {
		f, err := os.OpenFile(*capture, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			log.Fatal(err)
		}
		captureW = f // unbuffered, so os.Exit loses nothing
	}
	h := newHub(captureW)
	go h.watchPIDs(5 * time.Second)
	time.AfterFunc(*grace, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if len(h.sessions) == 0 {
			log.Printf("nothing attached within %s; exiting", *grace)
			os.Exit(0)
		}
	})

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(page)
	})
	mux.HandleFunc("GET /manifest", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(manifestJSON)
	})
	mux.HandleFunc("GET /events", h.serveEvents)
	mux.HandleFunc("POST /hook", h.serveHook)
	mux.HandleFunc("POST /attach", h.serveAttach)
	mux.HandleFunc("POST /detach", h.serveDetach)
	files := http.StripPrefix("/images/", http.FileServer(http.Dir(*assets)))
	mux.HandleFunc("GET /images/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "max-age=86400")
		files.ServeHTTP(w, r)
	})

	var summary []string
	for name, outfits := range sets {
		n := 0
		for _, exprs := range outfits {
			for _, f := range exprs {
				n += len(f)
			}
		}
		summary = append(summary, fmt.Sprintf("%s: %d images, %d outfits", name, n, len(outfits)))
	}
	sort.Strings(summary)
	log.Printf("sidecar on http://%s (%s)", *addr, strings.Join(summary, "; "))
	log.Fatal(http.ListenAndServe(*addr, mux))
}
