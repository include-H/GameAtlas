package repositories

import (
	"fmt"
	"strings"

	"github.com/jmoiron/sqlx"

	"github.com/hao/game/internal/domain"
)

// syncGameColumns 是全量/最近两个同步投影共用的精简列（不带正文与统计）。
const syncGameColumns = `
	g.public_id,
	g.title,
	g.title_alt,
	g.visibility,
	g.release_date,
	g.cover_image,
	g.series_id,
	s.name AS series_name,
	g.created_at,
	g.updated_at`

// ListAllForSync returns the lean full-catalog projection used by external
// sync clients (WikiAltas). Non-admin callers only see public games.
func (r *GameCatalogRepository) ListAllForSync(includeAll bool) ([]domain.SyncGame, error) {
	where, args := syncGameWhere(includeAll)
	query := fmt.Sprintf(`
		SELECT
			%s
		FROM games g
		LEFT JOIN series s ON s.id = g.series_id
		WHERE %s
		ORDER BY g.created_at DESC, g.id DESC
	`, syncGameColumns, where)

	stmt, stmtArgs, err := sqlx.Named(query, args)
	if err != nil {
		return nil, fmt.Errorf("build sync games query: %w", err)
	}
	stmt = r.games.db.Rebind(stmt)

	var games []domain.SyncGame
	if err := r.games.db.Select(&games, stmt, stmtArgs...); err != nil {
		return nil, fmt.Errorf("list sync games: %w", err)
	}
	return games, nil
}

// ListRecentForSync returns games created within the last params.Days days.
func (r *GameCatalogRepository) ListRecentForSync(params domain.GamesRecentParams) ([]domain.SyncGame, error) {
	where, args := syncGameWhere(params.IncludeAll)
	where += " AND julianday(g.created_at) >= julianday('now') - :days"
	args["days"] = params.Days
	args["limit"] = params.Limit

	query := fmt.Sprintf(`
		SELECT
			%s
		FROM games g
		LEFT JOIN series s ON s.id = g.series_id
		WHERE %s
		ORDER BY g.created_at DESC, g.id DESC
		LIMIT :limit
	`, syncGameColumns, where)

	stmt, stmtArgs, err := sqlx.Named(query, args)
	if err != nil {
		return nil, fmt.Errorf("build recent sync games query: %w", err)
	}
	stmt = r.games.db.Rebind(stmt)

	var games []domain.SyncGame
	if err := r.games.db.Select(&games, stmt, stmtArgs...); err != nil {
		return nil, fmt.Errorf("list recent sync games: %w", err)
	}
	return games, nil
}

func syncGameWhere(includeAll bool) (string, map[string]any) {
	where := []string{"1 = 1"}
	args := map[string]any{}
	if !includeAll {
		where = append(where, "g.visibility = :visibility")
		args["visibility"] = domain.GameVisibilityPublic
	}
	return strings.Join(where, " AND "), args
}
