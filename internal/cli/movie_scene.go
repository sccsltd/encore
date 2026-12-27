package cli

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Only fixed events cross this boundary. The target, Alexa request,
// Kodi credentials, device ID and title stay out of the scene protocol.
type movieScene struct {
	URL     string `json:"url"`
	Target  string `json:"target"`
	ctx     context.Context
	keyPath string
	skillID func() string
	log     *slog.Logger
}

func newMovieScene(ctx context.Context, dataDir string, skillID func() string, log *slog.Logger) *movieScene {
	s := &movieScene{ctx: ctx, keyPath: filepath.Join(dataDir, "movie-scene.key"), skillID: skillID, log: log}
	data, err := os.ReadFile(filepath.Join(dataDir, "movie-scene.json"))
	if os.IsNotExist(err) {
		return nil
	}
	if err == nil && json.Unmarshal(data, s) == nil && strings.TrimSpace(s.Target) != "" {
		u, e := url.Parse(s.URL)
		if e == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && u.Fragment == "" {
			return s
		}
	}
	log.Warn("Movies scene disabled: check movie-scene.json")
	return nil
}

func (s *movieScene) key() string {
	b, err := os.ReadFile(s.keyPath)
	if os.IsNotExist(err) {
		return ""
	}
	key := strings.TrimSpace(string(b))
	if _, e := hex.DecodeString(key); err != nil || e != nil || len(key) != 64 {
		s.log.Warn("Movies scene unavailable: check the local key file")
		return ""
	}
	return key
}

func (s *movieScene) launch() bool {
	if s.skillID() == "" {
		return false
	}
	key := s.key()
	if key == "" {
		return false
	}
	// The launch reply must not cancel the wake-up request.
	go func() {
		if !postMovieScene(s.ctx, s.URL, key, "open_kodi") {
			s.log.Warn("Movies scene was not acknowledged by Node-RED")
			return
		}
		s.log.Info("Movies scene acknowledged by Node-RED")
	}()
	return true
}

// A failed lighting check skips the optional question. Let the listener
// answer while the receiver and TV finish starting up.
func (s *movieScene) offerDim(ctx context.Context, target string) bool {
	if target != s.Target || s.skillID() == "" {
		return false
	}
	key := s.key()
	if key == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 750*time.Millisecond)
	defer cancel()

	return postMovieScene(ctx, s.URL, key, "lights_on")
}

func (s *movieScene) dimLights(target string) {
	if target != s.Target || s.skillID() == "" {
		return
	}
	key := s.key()
	if key == "" {
		return
	}
	// Kodi already accepted playback. The local action must not hold up
	// Alexa's response. The endpoint checks the bulbs again on receipt.
	go func() {
		if !postMovieScene(s.ctx, s.URL, key, "dim_lights") {
			s.log.Warn("Movies lighting request was not acknowledged")
			return
		}
		s.log.Info("Movies lighting request acknowledged")
	}()
}

// Check on selection, never in the background. Allow time for the Kodi
// command and response inside the remaining Alexa request budget.
func (s *movieScene) ready(ctx context.Context, target string) bool {
	if target != s.Target {
		return true
	}
	key := s.key()
	if key == "" {
		return false
	}
	until := time.Now().Add(4 * time.Second)
	if end, ok := ctx.Deadline(); ok && end.Add(-2*time.Second).Before(until) {
		until = end.Add(-2 * time.Second)
	}
	ctx, cancel := context.WithDeadline(ctx, until)
	defer cancel()
	start := time.Now()
	for ctx.Err() == nil {
		if postMovieScene(ctx, s.URL, key, "status") && ctx.Err() == nil {
			s.log.Info("Movies inputs ready", "wait", time.Since(start))
			return true
		}
		select {
		case <-ctx.Done():
		case <-time.After(350 * time.Millisecond):
		}
	}
	s.log.Info("Movies inputs unconfirmed, asking before retry", "wait", time.Since(start))
	return false
}

var sceneClient = &http.Client{
	Timeout:       2 * time.Second,
	Transport:     &http.Transport{DisableKeepAlives: true},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func postMovieScene(ctx context.Context, endpoint, key, event string) bool {
	var body string
	switch event {
	case "open_kodi":
		body = `{"event":"open_kodi"}`
	case "status":
		body = `{"event":"status"}`
	case "lights_on":
		body = `{"event":"lights_on"}`
	case "dim_lights":
		body = `{"event":"dim_lights"}`
	default:
		return false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(body))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Kodi-Scene", key)
	response, err := sceneClient.Do(req)
	if err != nil {
		return false
	}
	defer response.Body.Close()
	if event == "open_kodi" || event == "dim_lights" {
		return response.StatusCode == http.StatusAccepted
	}
	var state struct {
		Ready     bool   `json:"ready"`
		Triggered *bool  `json:"triggered"`
		Scene     string `json:"scene"`
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, 1025))
	return response.StatusCode == http.StatusOK && err == nil && len(data) <= 1024 && json.Unmarshal(data, &state) == nil &&
		state.Scene == "movies" && state.Triggered != nil && !*state.Triggered && state.Ready
}
