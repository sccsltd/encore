package api

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// Check the exported files, including the manifest, rather than just the UI counts.
func TestRoomOnlySkillPackage(t *testing.T) {
	var reference map[string][32]byte
	for _, empty := range []bool{true, false} {
		h := newHarness(t, harnessOpts{noKodi: empty})
		c := h.admin()
		var room Room
		c.json(http.MethodPost, "/api/v1/rooms", map[string]any{"name": "Kids Room"}, http.StatusCreated, &room)
		c.json(http.MethodPost, fmt.Sprintf("/api/v1/rooms/%d/aliases", room.ID),
			map[string]any{"alias": "kids bedroom"}, http.StatusCreated, nil)
		settings := map[string]any{
			"invocation": "kodi", "skill_name": "Kodi Home Cinema",
			"locales_enabled": []string{"en-GB"}, "content": []string{"movies", "tv"},
			"endpoint": map[string]any{"url": "https://example.org/api/v1/alexa"},
			"privacy": map[string]any{"uses_personal_info": false, "is_child_directed": false,
				"is_export_compliant": true, "contains_ads": false, "allows_purchases": false},
		}
		c.json(http.MethodPut, "/api/v1/skill/settings", settings, http.StatusOK, nil)
		if !empty {
			lib := h.libraryID(t)
			c.json(http.MethodPost, "/api/v1/aliases", map[string]any{
				"library_id": lib, "kind": "movie", "media_id": 6, "alias": "private cornetto film",
			}, http.StatusCreated, nil)
			var result MatchResult
			c.json(http.MethodPost, "/api/v1/match", map[string]any{
				"library_id": lib, "query": "private cornetto film",
			}, http.StatusOK, &result)
			require.Equal(t, "play", result.Decision)
			require.Equal(t, "Hot Fuzz", result.Candidates[0].Title)
		}
		var info SkillInfo
		c.json(http.MethodGet, "/api/v1/skill", nil, http.StatusOK, &info)
		require.NotNil(t, info.ModelSize.V)
		require.Zero(t, info.ModelSize.V.TitlesInModel)
		if !empty {
			require.Positive(t, info.ModelSize.V.TitlesServerOnly)
		}
		pkg := c.do(http.MethodGet, "/api/v1/skill/package", nil)
		require.Equal(t, http.StatusOK, pkg.status)
		zr, err := zip.NewReader(bytes.NewReader(pkg.body), int64(len(pkg.body)))
		require.NoError(t, err)
		files := map[string][32]byte{}
		for _, f := range zr.File {
			r, err := f.Open()
			require.NoError(t, err)
			data, err := io.ReadAll(r)
			require.NoError(t, err)
			require.NoError(t, r.Close())
			files[f.Name] = sha256.Sum256(data)
			if strings.HasSuffix(f.Name, "/en-GB.json") {
				model := strings.ToLower(string(data))
				require.Contains(t, model, "kids bedroom")
				require.NotContains(t, model, "private cornetto film")
				require.NotContains(t, model, "hot fuzz")
			}
		}
		require.Contains(t, files, "skill-package/interactionModels/custom/en-GB.json")
		if empty {
			reference = files
		} else {
			require.Equal(t, reference, files, "every file must match the export with no Kodi source")
		}
	}
}
