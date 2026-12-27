package app

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nightah/encore/internal/adapter/alexa"
)

// Exercise the UK Alexa adapter, indexed library and Kodi JSON-RPC client
// together. The test Kodi server records the commands without using a player.
func TestUKVoiceControls(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		h := newHarness(t, true)
		h.waitIndexed(t)
		send := func(intent string, values map[string]string, method, want string) {
			t.Helper()
			slots := map[string]alexa.Slot{}
			for k, v := range values {
				slots[k] = alexa.Slot{Name: k, Value: v}
			}
			req := alexa.RequestEnvelope{Version: "1.0", Request: alexa.Request{Type: alexa.TypeIntent, RequestID: "test-" + intent, Locale: "en-GB", Intent: alexa.Intent{Name: intent, Slots: slots}}}
			req.Context.System.Device.DeviceID = testDevice
			req.Session.New = true
			data, err := json.Marshal(req)
			require.NoError(t, err)
			count := len(h.kodi.CallsTo(method))
			rec := httptest.NewRecorder()
			h.handler.ServeBody(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/alexa", bytes.NewReader(data)), data)
			require.Equal(t, http.StatusOK, rec.Code)
			calls := h.kodi.CallsTo(method)
			require.Len(t, calls, count+1, "%s: %s", intent, rec.Body.String())
			require.Contains(t, string(calls[count].Params), want, intent)
		}
		send("PlayMedia", map[string]string{"Query": "Hot Fuzz"}, "Player.Open", `"movieid":6`)
		send("AMAZON.PauseIntent", nil, "Player.PlayPause", `"play":false`)
		send("AMAZON.ResumeIntent", nil, "Player.PlayPause", `"play":true`)
		send("Subtitles", map[string]string{"SubtitleAction": "on"}, "Player.SetSubtitle", `"subtitle":"on"`)
		send("Subtitles", map[string]string{"SubtitleAction": "off"}, "Player.SetSubtitle", `"subtitle":"off"`)
		send("PlayerSeek", map[string]string{"SeekDirection": "forward", "Duration": "PT30S"}, "Player.Seek", `"seconds":30`)
		send("WatchNextEpisode", map[string]string{"Show": "Severance"}, "Player.Open", `"episodeid":102`)
		send("AMAZON.NextIntent", nil, "Player.Open", `"episodeid":103`)
	})
}
