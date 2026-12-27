package cli

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPostMovieScene(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "POST", r.Method)
		assert.Equal(t, "test-only", r.Header.Get("X-Kodi-Scene"))
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		b, err := io.ReadAll(r.Body)
		assert.NoError(t, err)
		assert.JSONEq(t, `{"event":"open_kodi"}`, string(b))
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()
	require.True(t, postMovieScene(t.Context(), server.URL, "test-only", "open_kodi"))
	redirect := httptest.NewServer(http.RedirectHandler(server.URL, http.StatusTemporaryRedirect))
	defer redirect.Close()
	require.False(t, postMovieScene(t.Context(), redirect.URL, "test-only", "open_kodi"))
}

func TestMovieSceneWakeAndBudget(t *testing.T) {
	dir := t.TempDir()
	id := func() string { return "test" }
	log := slog.New(slog.DiscardHandler)
	ctx := t.Context()
	require.Nil(t, newMovieScene(ctx, dir, id, log))
	config := filepath.Join(dir, "movie-scene.json")
	require.NoError(t, os.WriteFile(config, []byte(`{"url":"file:///root","target":"Lounge"}`), 0600))
	require.Nil(t, newMovieScene(ctx, dir, id, log))

	var checks atomic.Int32
	launch := make(chan bool, 1)
	key := strings.Repeat("a", 64)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, key, r.Header.Get("X-Kodi-Scene"))
		body, _ := io.ReadAll(r.Body)
		switch string(body) {
		case `{"event":"open_kodi"}`:
			w.WriteHeader(http.StatusAccepted)
			launch <- true
		case `{"event":"status"}`:
			_, _ = fmt.Fprintf(w, `{"scene":"movies","triggered":false,"ready":%t}`, checks.Add(1) == 2)
		default:
			t.Error("unexpected scene payload")
		}
	}))
	defer server.Close()
	require.NoError(t, os.WriteFile(config, fmt.Appendf(nil, `{"url":%q,"target":"Lounge"}`, server.URL), 0600))
	s := newMovieScene(ctx, dir, id, log)
	require.NotNil(t, s)
	require.False(t, s.launch(), "disabled without key")
	require.NoError(t, os.WriteFile(s.keyPath, []byte(key), 0600))
	require.False(t, newMovieScene(ctx, dir, func() string { return "" }, log).launch(), "no skill ID")
	require.True(t, s.launch())
	select {
	case <-launch:
	case <-time.After(2 * time.Second):
		t.Fatal("no launch")
	}
	require.True(t, s.ready(ctx, "Bedroom"))
	require.Zero(t, checks.Load())
	require.True(t, s.ready(ctx, "Lounge"))
	require.EqualValues(t, 2, checks.Load())
	late, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	require.False(t, s.ready(late, "Lounge"))
	require.EqualValues(t, 2, checks.Load(), "reserve time for Kodi even if verification took too long")
	short, stop := context.WithTimeout(ctx, 2250*time.Millisecond)
	defer stop()
	require.False(t, s.ready(short, "Lounge"))
	require.NoError(t, short.Err())
	require.EqualValues(t, 3, checks.Load())
}

func TestMovieSceneReadinessRequiresConfirmation(t *testing.T) {
	for _, body := range []string{`{"ready":true}`, `{"ready":true,"triggered":true,"scene":"movies"}`, `{"ready":true,"triggered":false,"scene":"other"}`, "unavailable"} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, body) }))
		require.False(t, postMovieScene(t.Context(), server.URL, "test-only", "status"))
		server.Close()
	}
}

func TestSceneLightingProtocol(t *testing.T) {
	var probes atomic.Int32
	ack := make(chan bool, 2)
	key := strings.Repeat("b", 64)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, key, r.Header.Get("X-Kodi-Scene"))
		b, _ := io.ReadAll(r.Body)
		switch string(b) {
		case `{"event":"lights_on"}`:
			_, _ = fmt.Fprintf(w, `{"scene":"movies","triggered":false,"ready":%t}`, probes.Add(1) == 2)
		case `{"event":"dim_lights"}`:
			w.WriteHeader(http.StatusAccepted)
			ack <- true
		default:
			t.Error("unexpected scene payload")
		}
	}))
	defer server.Close()
	s := &movieScene{ctx: t.Context(), URL: server.URL, Target: "Lounge", skillID: func() string { return "configured" }, keyPath: filepath.Join(t.TempDir(), "movie-scene.key"), log: slog.New(slog.DiscardHandler)}
	require.False(t, s.offerDim(t.Context(), "Lounge"))
	require.NoError(t, os.WriteFile(s.keyPath, []byte(key), 0600))
	require.False(t, s.offerDim(t.Context(), "Bedroom"))
	s.dimLights("Bedroom")
	require.False(t, s.offerDim(t.Context(), "Lounge"))
	require.True(t, s.offerDim(t.Context(), "Lounge"))
	require.EqualValues(t, 2, probes.Load())
	require.Empty(t, ack)
	s.dimLights("Lounge")
	select {
	case <-ack:
	case <-time.After(2 * time.Second):
		t.Fatal("no lighting request")
	}
}
