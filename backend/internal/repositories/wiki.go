package repositories

import (
	"fmt"
	"strings"

	"github.com/jmoiron/sqlx"

	"github.com/hao/game/internal/domain"
)

type WikiRepository struct {
	db *sqlx.DB
}

func NewWikiRepository(db *sqlx.DB) *WikiRepository {
	return &WikiRepository{db: db}
}

func (r *WikiRepository) Update(gameID int64, content string, changeSummary *string, summary *string, historyLimit int) (*domain.Game, error) {
	tx, err := r.db.Beginx()
	if err != nil {
		return nil, fmt.Errorf("begin wiki update: %w", err)
	}

	setClauses := []string{"wiki_content = ?", "updated_at = CURRENT_TIMESTAMP"}
	args := []any{content}
	if summary != nil {
		// 简介给了就覆盖；空白清成 NULL，和聚合更新里 trimStringPtr 的语义一致。
		setClauses = append(setClauses, "summary = ?")
		if *summary == "" {
			args = append(args, nil)
		} else {
			args = append(args, *summary)
		}
	}
	args = append(args, gameID)

	if _, err := tx.Exec(
		fmt.Sprintf("UPDATE games SET %s WHERE id = ?", strings.Join(setClauses, ", ")),
		args...,
	); err != nil {
		_ = tx.Rollback()
		return nil, fmt.Errorf("update wiki content: %w", err)
	}

	if _, err := tx.Exec(`
		INSERT INTO wiki_history (game_id, content, change_summary)
		VALUES (?, ?, ?)
	`, gameID, content, changeSummary); err != nil {
		_ = tx.Rollback()
		return nil, fmt.Errorf("insert wiki history: %w", err)
	}

	if historyLimit > 0 {
		if _, err := tx.Exec(`
			DELETE FROM wiki_history
			WHERE game_id = ?
			  AND id NOT IN (
			    SELECT id
			    FROM wiki_history
			    WHERE game_id = ?
			    ORDER BY id DESC
			    LIMIT ?
			  )
		`, gameID, gameID, historyLimit); err != nil {
			_ = tx.Rollback()
			return nil, fmt.Errorf("prune wiki history: %w", err)
		}
	}

	var game domain.Game
	if err := tx.Get(&game, `
		SELECT id, title, wiki_content, updated_at
		FROM games
		WHERE id = ?
	`, gameID); err != nil {
		_ = tx.Rollback()
		return nil, fmt.Errorf("reload wiki content: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit wiki update: %w", err)
	}

	return &game, nil
}

func (r *WikiRepository) ListHistory(gameID int64) ([]domain.WikiHistoryEntry, error) {
	var items []domain.WikiHistoryEntry
	err := r.db.Select(&items, `
		SELECT id, game_id, content, change_summary, created_at
		FROM wiki_history
		WHERE game_id = ?
		ORDER BY id DESC
	`, gameID)
	if err != nil {
		return nil, fmt.Errorf("list wiki history: %w", err)
	}
	return items, nil
}
