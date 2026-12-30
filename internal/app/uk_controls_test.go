package app

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nightah/encore/internal/adapter/alexa"
)

func TestUKMovieResume(t *testing.T) {
	for _, answer := range []string{"AMAZON.YesIntent", "AMAZON.NoIntent", "AMAZON.CancelIntent", "completed"} {
		t.Run(answer, func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				h := newHarness(t, true)
				h.waitIndexed(t)
				h.handler.OnLaunch = func() bool { return true }
				h.handler.AskResume = true
				h.handler.OfferDim = func(context.Context, string) bool { return true }
				dim := 0
				h.handler.DimLights = func(string) { dim++ }
				checks := 0
				h.handler.VideoReady = func(context.Context, string) bool { checks++; return checks > 1 }
				req := alexa.RequestEnvelope{Version: "1.0", Request: alexa.Request{Type: alexa.TypeLaunch, RequestID: "launch", Locale: "en-GB"}}
				req.Context.System.Device.DeviceID = testDevice
				send := func(name, query string) string {
					t.Helper()
					if name != "" {
						req.Request.Type = alexa.TypeIntent
						req.Request.RequestID = "test-" + name
						req.Request.Intent = alexa.Intent{Name: name, Slots: map[string]alexa.Slot{"Query": {Name: "Query", Value: query}}}
					}
					data, err := json.Marshal(req)
					require.NoError(t, err)
					rec := httptest.NewRecorder()
					h.handler.ServeBody(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/alexa", bytes.NewReader(data)), data)
					var resp alexa.ResponseEnvelope
					require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
					req.Session.Attributes = resp.SessionAttributes
					return speech(resp)
				}
				send("", "")
				if answer == "completed" {
					require.Equal(t, "Shall I dim the lights?", send("PlayMedia", "hot fuzz"))
					return
				}
				question := send("PlayMedia", "dune part two")
				require.Contains(t, question, "Shall I resume from")
				require.Contains(t, question, "hour")
				require.Empty(t, h.kodi.CallsTo("Player.Open"))
				lights := send(answer, "")
				if answer == "AMAZON.CancelIntent" {
					require.Empty(t, h.kodi.CallsTo("Player.Open"))
					return
				}
				require.Equal(t, "Shall I dim the lights?", lights)
				require.Contains(t, send("AMAZON.YesIntent", ""), "try playing")
				require.Zero(t, dim)
				require.Empty(t, h.kodi.CallsTo("Player.Open"))
				send("AMAZON.YesIntent", "")
				calls := h.kodi.CallsTo("Player.Open")
				require.Len(t, calls, 1)
				require.Equal(t, 1, dim)
				params := string(calls[0].Params)
				require.Contains(t, params, `"movieid":3`)
				if answer == "AMAZON.NoIntent" {
					require.Contains(t, params, `"resume":false`)
				} else {
					require.Contains(t, params, `"hours":1`)
				}
			})
		})
	}
}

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
