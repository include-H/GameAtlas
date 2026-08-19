package repositories

import (
	"fmt"

	"github.com/jmoiron/sqlx"

	"github.com/hao/game/internal/domain"
)

type StartScreenColumnsRepository struct {
	db *sqlx.DB
}

func NewStartScreenColumnsRepository(db *sqlx.DB) *StartScreenColumnsRepository {
	return &StartScreenColumnsRepository{db: db}
}

func (r *StartScreenColumnsRepository) List() ([]domain.StartScreenColumn, error) {
	var columns []domain.StartScreenColumn
	err := r.db.Select(&columns, `
		SELECT id, name, sort_order, created_at, updated_at
		FROM start_screen_columns
		ORDER BY sort_order ASC, id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list start screen columns: %w", err)
	}
	if columns == nil {
		return []domain.StartScreenColumn{}, nil
	}
	return columns, nil
}
