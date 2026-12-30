package app

import (
	"bytes"
	"encoding/json"
	"github.com/nightah/encore/internal/adapter/alexa"
	"github.com/nightah/encore/internal/core/match"
	"github.com/nightah/encore/internal/core/media"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"testing"
)

func TestConfirmedSpelling(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		h := newHarness(t, true)
		h.waitIndexed(t)
		h.handler.LearnTitle = h.app.LearnTitle
		for _, inst := range h.app.instances {
			// Substitute the displayed title of an existing playable fixture.
			ref := media.Ref{Kind: media.KindMovie, ID: 6}
			require.NoError(t, inst.Index.Upsert(match.Doc{ID: docID(ref), Kind: ref.Kind, Ref: ref, Title: "LEGO DREAMZzz"}))
			for _, answer := range []string{"AMAZON.NoIntent", "AMAZON.YesIntent"} {
				question := h.sayIn(t, "en-GB", "PlayMedia", "Query", "lego dreams")
				require.Contains(t, speech(question), "DREAMZzz")
				require.Empty(t, h.kodi.CallsTo("Player.Open"))
				env := alexa.RequestEnvelope{Version: "1.0", Request: alexa.Request{Type: alexa.TypeIntent, RequestID: answer, Locale: "en-GB", Intent: alexa.Intent{Name: answer}}}
				env.Context.System.Device.DeviceID = testDevice
				env.Session.Attributes = question.SessionAttributes
				data, err := json.Marshal(env)
				require.NoError(t, err)
				rec := httptest.NewRecorder()
				h.handler.ServeBody(rec, httptest.NewRequestWithContext(t.Context(), "POST", "/api/v1/alexa", bytes.NewReader(data)), data)
				rows, err := h.app.db.Aliases().List(t.Context(), inst.id)
				require.NoError(t, err)
				if answer == "AMAZON.NoIntent" {
					require.Empty(t, rows)
					continue
				}
				require.Len(t, rows, 1)
				require.Equal(t, ref, rows[0].Media)
				r, err := inst.Index.Search(t.Context(), match.Query{Text: "lego dreams"})
				require.NoError(t, err)
				require.Equal(t, match.DecisionPlay, r.Decision)
				require.Equal(t, ref, r.Candidates[0].Doc.Ref)
			}
		}
	})
}
