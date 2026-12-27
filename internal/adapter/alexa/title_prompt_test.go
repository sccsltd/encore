package alexa

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUKTitlePrompt(t *testing.T) {
	for _, query := range []string{"Hot Fuzz", "play Hot Fuzz", "Hot Fuzz in the bedroom", "help", "cancel", "stop", "Dune"} {
		t.Run(query, func(t *testing.T) {
			h, lounge, bedroom, _ := newRoomHandler(t)
			req := RequestEnvelope{Version: "1.0", Request: Request{Type: TypeLaunch, Locale: "en-GB"}}
			req.Context.System.Device.DeviceID = linkedDevice
			send := func() ResponseEnvelope {
				body, err := json.Marshal(req)
				require.NoError(t, err)
				var reply ResponseEnvelope
				require.NoError(t, json.Unmarshal(serveBody(t, h, body), &reply))
				return reply
			}
			open := send()
			require.Empty(t, lounge.Calls())
			require.Empty(t, bedroom.Calls())
			require.False(t, *open.Response.ShouldEndSession)
			require.Equal(t, "What would you like to watch?", open.Response.OutputSpeech.Text)
			require.Len(t, open.Response.Directives, 1)
			d := open.Response.Directives[0]
			require.Equal(t, "Dialog.ElicitSlot", d.Type)
			require.Equal(t, "Query", d.SlotToElicit)
			require.Equal(t, "PlayMedia", d.UpdatedIntent.Name)
			require.Contains(t, d.UpdatedIntent.Slots, "Query")
			req.Session.Attributes = open.SessionAttributes
			req.Request.Type = TypeIntent
			req.Request.Intent = Intent{Name: d.UpdatedIntent.Name, Slots: map[string]Slot{
				"Query": {Name: "Query", Value: query},
			}}
			resp := send()
			switch query {
			case "Hot Fuzz", "play Hot Fuzz":
				require.Equal(t, []string{"Play movie/4 resume"}, lounge.Calls())
				require.Empty(t, bedroom.Calls())
			case "Hot Fuzz in the bedroom":
				require.Empty(t, lounge.Calls())
				require.Equal(t, []string{"Play movie/4 resume"}, bedroom.Calls())
			case "help", "Dune":
				require.Empty(t, lounge.Calls())
				require.False(t, *resp.Response.ShouldEndSession)
				require.Len(t, resp.Response.Directives, 1)
				if query == "help" {
					require.Equal(t, "Query", resp.Response.Directives[0].SlotToElicit)
				} else {
					require.Equal(t, "Answer", resp.Response.Directives[0].SlotToElicit)
					require.NotContains(t, resp.SessionAttributes, sessionTitle)
				}
			default:
				require.True(t, *resp.Response.ShouldEndSession)
				require.Empty(t, lounge.Calls())
				require.Empty(t, bedroom.Calls())
			}
		})
	}
}
