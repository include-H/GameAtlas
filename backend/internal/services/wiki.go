package services

import (
	"strings"

	"github.com/hao/game/internal/domain"
	"github.com/hao/game/internal/repositories"
)

type WikiService struct {
	gamesRepo        gameDetailReadRepository
	wikiRepo         *repositories.WikiRepository
	wikiHistoryLimit int
}

type WikiDocument struct {
	GameID       int64
	Title        string
	Content      *string
	UpdatedAt    string
	HistoryCount int
}

func NewWikiService(gamesRepo gameDetailReadRepository, wikiRepo *repositories.WikiRepository, wikiHistoryLimit int) *WikiService {
	return &WikiService{
		gamesRepo:        gamesRepo,
		wikiRepo:         wikiRepo,
		wikiHistoryLimit: wikiHistoryLimit,
	}
}

func (s *WikiService) ResolveGameID(publicID string) (int64, error) {
	id, err := s.gamesRepo.ResolveIDByPublicID(publicID)
	if err != nil {
		return 0, normalizeRepoError(err)
	}
	return id, nil
}

func (s *WikiService) Get(gameID int64, includeAll bool) (*WikiDocument, error) {
	game, err := s.gamesRepo.GetByID(gameID)
	if err != nil {
		return nil, normalizeRepoError(err)
	}
	if !includeAll && game.Visibility == domain.GameVisibilityPrivate {
		return nil, domain.ErrNotFound
	}

	return &WikiDocument{
		GameID:    game.ID,
		Title:     game.Title,
		Content:   game.WikiContent,
		UpdatedAt: game.UpdatedAt,
	}, nil
}

func (s *WikiService) Update(gameID int64, input domain.WikiWriteInput) (*WikiDocument, error) {
	if _, err := s.gamesRepo.GetByID(gameID); err != nil {
		return nil, normalizeRepoError(err)
	}

	content := strings.TrimSpace(input.Content)
	changeSummary := trimStringPtr(input.ChangeSummary)
	// 2026-09-12: 简介是可选的反哺字段，三态进——缺省(nil)不动、空白清空、有值覆盖。
	// "给了但为空白"保留成非 nil 的空串，交给 repo 与聚合更新一样写成 NULL。
	summary := input.Summary
	if summary != nil {
		trimmed := strings.TrimSpace(*summary)
		summary = &trimmed
	}
	game, err := s.wikiRepo.Update(gameID, content, changeSummary, summary, s.wikiHistoryLimit)
	if err != nil {
		return nil, normalizeRepoError(err)
	}

	return &WikiDocument{
		GameID:    game.ID,
		Title:     game.Title,
		Content:   game.WikiContent,
		UpdatedAt: game.UpdatedAt,
	}, nil
}

func (s *WikiService) History(gameID int64, includeAll bool) ([]domain.WikiHistoryEntry, error) {
	game, err := s.gamesRepo.GetByID(gameID)
	if err != nil {
		return nil, normalizeRepoError(err)
	}
	if !includeAll && game.Visibility == domain.GameVisibilityPrivate {
		return nil, domain.ErrNotFound
	}
	items, err := s.wikiRepo.ListHistory(gameID)
	if err != nil {
		return nil, err
	}
	if items == nil {
		return []domain.WikiHistoryEntry{}, nil
	}
	return items, nil
}
