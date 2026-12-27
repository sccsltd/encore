package alexa

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMovieLightingDialogue(t *testing.T) {
	for _, tc := range []struct {
		name, answer      string
		wantPlay, wantDim bool
	}{
		{"yes", "AMAZON.YesIntent", true, true},
		{"no", "AMAZON.NoIntent", true, false},
		{"cancel", "AMAZON.CancelIntent", false, false},
		{"stop", "AMAZON.StopIntent", false, false},
		{"already dim", "", true, false},
		{"other room", "", true, false},
		{"one shot", "", true, false},
		{"failed playback", "AMAZON.YesIntent", false, false},
		{"retry yes", "AMAZON.YesIntent", true, true},
		{"retry after no", "AMAZON.NoIntent", true, false},
		{"retry cancelled", "AMAZON.YesIntent", false, false},
		{"help", "AMAZON.YesIntent", true, true},
		{"episode", "AMAZON.YesIntent", true, true},
		{"timeout", "", false, false},
		{"simulated", "", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, lounge, bedroom, _ := newRoomHandler(t)
			req := RequestEnvelope{Version: "1.0", Request: Request{Type: TypeLaunch, Locale: "en-GB", RequestID: "launch"}}
			req.Context.System.Device.DeviceID = linkedDevice
			h.OnLaunch = func() bool { return true }
			h.Simulating = func() bool { return tc.name == "simulated" }
			offers, dimmed, checks := 0, 0, 0
			h.OfferDim = func(ctx context.Context, target string) bool {
				if target != "Lounge" {
					return false
				}
				offers++
				return tc.name != "already dim"
			}
			h.DimLights = func(target string) {
				require.Equal(t, "Lounge", target)
				calls := lounge.Calls()
				require.NotEmpty(t, calls)
				require.True(t, strings.HasPrefix(calls[len(calls)-1], "Play "), "only after playback")
				dimmed++
			}
			h.VideoReady = func(ctx context.Context, target string) bool {
				checks++
				return !strings.HasPrefix(tc.name, "retry") || checks > 1
			}
			send := func(name, query string) ResponseEnvelope {
				t.Helper()
				if name != "" {
					req.Request.Type = TypeIntent
					if name == TypeSessionEnded {
						req.Request.Type = TypeSessionEnded
					}
					req.Request.RequestID = "test-" + name
					req.Request.Intent = Intent{Name: name, Slots: map[string]Slot{"Query": {Name: "Query", Value: query}}}
				}
				data, err := json.Marshal(req)
				require.NoError(t, err)
				var res ResponseEnvelope
				require.NoError(t, json.Unmarshal(serveBody(t, h, data), &res))
				req.Session.Attributes = res.SessionAttributes
				return res
			}
			if tc.name != "one shot" {
				send("", "")
			}
			query := "hot fuzz"
			if tc.name == "other room" {
				query += " in the bedroom"
			}
			if tc.name == "episode" {
				query = "severance"
			}
			reply := send("PlayMedia", query)
			if tc.answer != "" || tc.name == "timeout" {
				require.Equal(t, 1, offers)
				require.Equal(t, 0, dimmed)
				require.Equal(t, 0, checks)
				require.False(t, *reply.Response.ShouldEndSession)
				require.Equal(t, "Shall I dim the lights?", reply.Response.OutputSpeech.Text)
				require.Empty(t, reply.Response.Directives)
				attrs, err := json.Marshal(reply.SessionAttributes)
				require.NoError(t, err)
				require.NotContains(t, strings.ToLower(string(attrs)), query)
				if tc.name == "help" {
					send("AMAZON.HelpIntent", "")
				}
				if tc.name == "failed playback" {
					lounge.Err = errors.New("offline")
				}
				if tc.name == "timeout" {
					send(TypeSessionEnded, "")
				} else {
					reply = send(tc.answer, "")
				}
				if strings.HasPrefix(tc.name, "retry") {
					require.Equal(t, 0, dimmed)
					require.False(t, *reply.Response.ShouldEndSession)
					require.Contains(t, reply.Response.OutputSpeech.Text, "try playing Hot Fuzz again")
					if tc.name == "retry cancelled" {
						send("AMAZON.NoIntent", "")
					} else {
						send("AMAZON.YesIntent", "")
					}
				}
				require.Equal(t, 1, offers)
			} else if tc.name != "already dim" {
				require.Zero(t, offers)
			}
			var played []string
			for _, call := range append(lounge.Calls(), bedroom.Calls()...) {
				if strings.HasPrefix(call, "Play ") {
					played = append(played, call)
				}
			}
			switch {
			case !tc.wantPlay:
				require.Empty(t, played)
			case tc.name == "episode":
				require.Equal(t, []string{"Play episode/102 resume"}, played)
			default:
				require.Equal(t, []string{"Play movie/4 resume"}, played)
			}
			if tc.wantDim {
				require.Equal(t, 1, dimmed)
			} else {
				require.Zero(t, dimmed)
			}
		})
	}
}
