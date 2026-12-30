package app

import (
	"context"

	"unicode/utf8"

	"github.com/nightah/encore/internal/core/actions"
	"github.com/nightah/encore/internal/core/match"
	"github.com/nightah/encore/internal/core/media"
	"github.com/nightah/encore/internal/store"
)

// LearnTitle rechecks the whole video library, including titles excluded
// by a movie-only or show-only request. A stale confirmation cannot retarget it.
func (a *App) LearnTitle(ctx context.Context, target string, c actions.Choice) error {
	if c.Ref.Kind != media.KindMovie && c.Ref.Kind != media.KindTVShow || utf8.RuneCountInString(c.Heard) > 140 {
		return nil
	}
	a.mu.RLock()
	var g *group
	for _, i := range a.instances {
		if i.name == target {
			g = i.group
			break
		}
	}
	a.mu.RUnlock()
	if g == nil {
		return nil
	}
	a.aliasWrite.Lock()
	defer a.aliasWrite.Unlock()
	res, err := g.index.Search(ctx, match.Query{Text: c.Heard, Kinds: []media.Kind{media.KindMovie, media.KindTVShow}})
	if err != nil {
		return err
	}
	if res.Decision != match.DecisionAsk || len(res.Candidates) == 0 || !res.ConfirmOnly {
		return nil
	}
	doc := res.Candidates[0].Doc
	if doc.Ref != c.Ref || doc.Title != c.Title || doc.ID != c.DocID || res.Normalized == "" || g.index.Normalize(doc.Title) == res.Normalized {
		return nil
	}
	return a.saveAlias(ctx, g, &store.TitleAlias{KodiInstanceID: g.source.id, Media: c.Ref, Alias: c.Heard}, 0)
}

// SaveAlias serialises dashboard changes with voice confirmations.
func (a *App) SaveAlias(ctx context.Context, row *store.TitleAlias, replaceID int64) error {
	a.mu.RLock()
	inst := a.instances[row.KodiInstanceID]
	a.mu.RUnlock()
	if inst == nil || inst.group == nil {
		return store.ErrNotFound
	}
	a.aliasWrite.Lock()
	defer a.aliasWrite.Unlock()
	return a.saveAlias(ctx, inst.group, row, replaceID)
}

func (a *App) saveAlias(ctx context.Context, g *group, row *store.TitleAlias, replaceID int64) error {
	norm := g.index.Normalize(row.Alias)
	if norm == "" || g.index.Conflicts(row.Alias, docID(row.Media)) {
		return store.ErrConflict
	}
	for _, id := range g.memberIDs() {
		rows, err := a.db.Aliases().List(ctx, id)
		if err != nil {
			return err
		}
		for _, r := range rows {
			if replaceID != 0 && r.ID == replaceID && r.Media == row.Media {
				row.ID = r.ID
				row.KodiInstanceID = id
			} else if g.index.Normalize(r.Alias) == norm {
				return store.ErrConflict
			}
		}
	}
	var err error
	if replaceID != 0 {
		if row.ID == 0 {
			return store.ErrNotFound
		}
		err = a.db.Aliases().Rename(ctx, row)
	} else {
		err = a.db.Aliases().Add(ctx, row)
	}
	if err != nil {
		return err
	}
	if err = a.refreshAliases(ctx, g); err != nil {
		a.log.Warn("Refreshing local aliases", "error", err)
	}
	return nil
}
