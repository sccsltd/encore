package match

import (
	"github.com/nightah/encore/internal/core/media"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestSpokenTitles(t *testing.T) {
	for title, query := range map[string]string{"LEGO DREAMZzz": "Lego Dreams", "WALL·E": "wall e", "Se7en": "seven", "The LEGO NINJAGO Movie": "lego ninja go movie", "M3GAN": "megan"} {
		t.Run(title, func(t *testing.T) {
			ix, err := New("en-GB", Config{})
			require.NoError(t, err)
			defer ix.Close()
			d := Doc{ID: "1", Title: title, Kind: media.KindMovie}
			require.NoError(t, ix.Upsert(d, Doc{ID: "2", Title: "Robot Dreams", Kind: media.KindMovie}))
			search := func() Result { r, e := ix.Search(t.Context(), Query{Text: query}); require.NoError(t, e); return r }
			r := search()
			require.NotEmpty(t, r.Candidates)
			require.Equal(t, "1", r.Candidates[0].Doc.ID)
			if ix.Normalize(title) != ix.Normalize(query) {
				require.True(t, r.ConfirmOnly)
				require.Equal(t, DecisionAsk, r.Decision)
			} else {
				require.Equal(t, DecisionPlay, r.Decision)
			}
			require.NoError(t, ix.Upsert(Doc{ID: "3", Title: query, Kind: media.KindTVShow}))
			require.True(t, ix.Conflicts(query, "1"))
			if ix.Normalize(title) != ix.Normalize(query) {
				require.Equal(t, "3", search().Candidates[0].Doc.ID)
			} else {
				require.Equal(t, DecisionAsk, search().Decision)
			}
			require.NoError(t, ix.Delete("3"))
			d.Aliases = []string{query}
			require.NoError(t, ix.Upsert(d))
			require.Equal(t, DecisionPlay, search().Decision)
		})
	}
}
