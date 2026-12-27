package alexa

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMovieSceneOnlyAtLaunch(t *testing.T) {
	h, _, _ := newHandler(t)
	count := 0
	h.OnLaunch = func() bool { count++; return true }
	req := RequestEnvelope{Version: "1.0", Request: Request{Type: TypeLaunch, Locale: "en-GB", RequestID: "test"}}
	req.Context.System.Device.DeviceID = linkedDevice
	send := func() {
		data, err := json.Marshal(req)
		require.NoError(t, err)
		serveBody(t, h, data)
	}
	h.Simulating = func() bool { return true }
	send()
	require.Zero(t, count)
	h.Simulating = func() bool { return false }
	send()
	require.Equal(t, 1, count)
	req.Request.Type = TypeIntent
	req.Request.Intent = Intent{Name: "PlayMedia", Slots: map[string]Slot{"Query": {Name: "Query", Value: "hot fuzz"}}}
	send()
	req.Request.Type = TypeSessionEnded
	send()
	require.Equal(t, 1, count)
}

func TestMovieSceneSelection(t *testing.T) {
	for _, answer := range []string{"AMAZON.YesIntent", "AMAZON.NoIntent", "AMAZON.CancelIntent", "AMAZON.StopIntent"} {
		t.Run(answer, func(t *testing.T) {
			h, backend, _ := newHandler(t)
			launches, checks := 0, 0
			h.OnLaunch = func() bool { launches++; return true }
			h.VideoReady = func(_ context.Context, target string) bool {
				assert.Equal(t, "Lounge", target)
				checks++
				return checks > 1
			}
			req := RequestEnvelope{Version: "1.0", Request: Request{Type: TypeLaunch, Locale: "en-GB", RequestID: "test"}}
			req.Context.System.Device.DeviceID = linkedDevice
			send := func(intent, query string) ResponseEnvelope {
				if intent != "" {
					req.Request.Type = TypeIntent
					req.Request.Intent = Intent{Name: intent, Slots: map[string]Slot{"Query": {Name: "Query", Value: query}}}
				}
				b, err := json.Marshal(req)
				require.NoError(t, err)
				var reply ResponseEnvelope
				require.NoError(t, json.Unmarshal(serveBody(t, h, b), &reply))
				req.Session.Attributes = reply.SessionAttributes
				return reply
			}
			send("", "")
			require.Zero(t, checks)
			wait := send("PlayMedia", "hot fuzz")
			require.Empty(t, backend.Calls())
			require.False(t, *wait.Response.ShouldEndSession)
			require.Contains(t, wait.Response.OutputSpeech.Text, "try playing Hot Fuzz again")
			require.Equal(t, 1, checks)
			reply := send(answer, "")
			require.True(t, *reply.Response.ShouldEndSession)
			require.Equal(t, 1, launches)
			if answer == "AMAZON.YesIntent" {
				require.Equal(t, 2, checks)
				require.Equal(t, []string{"Play movie/4 resume"}, backend.Calls())
			} else {
				require.Equal(t, 1, checks)
				require.Empty(t, backend.Calls())
			}
			before := checks
			send("PlayMedia", "hot fuzz")
			require.Equal(t, before, checks, "standalone play skips scene checks")
			require.Equal(t, 1, launches)
		})
	}
}
