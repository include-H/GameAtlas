package services

import (
	"testing"

	"github.com/hao/game/internal/domain"
)

func TestGameCatalogServiceSyncAllHonorsVisibilityAndSeries(t *testing.T) {
	db := openServicesTestDB(t)
	defer func() { _ = db.Close() }()

	result, err := db.Exec(`INSERT INTO series (name, slug) VALUES (?, ?)`, "使命召唤", "call-of-duty")
	if err != nil {
		t.Fatalf("insert series: %v", err)
	}
	seriesID, err := result.LastInsertId()
	if err != nil {
		t.Fatalf("series LastInsertId returned error: %v", err)
	}

	publicID := insertServicesTestGame(t, db, "sync-pub", "公开游戏", domain.GameVisibilityPublic)
	insertServicesTestGame(t, db, "sync-priv", "私有游戏", domain.GameVisibilityPrivate)
	if _, err := db.Exec(`UPDATE games SET series_id = ? WHERE id = ?`, seriesID, publicID); err != nil {
		t.Fatalf("link series: %v", err)
	}

	service := newServicesCatalogService(db)

	anonymous, err := service.SyncAll(false)
	if err != nil {
		t.Fatalf("SyncAll(false) returned error: %v", err)
	}
	if len(anonymous) != 1 {
		t.Fatalf("len(anonymous) = %d, want 1", len(anonymous))
	}
	if anonymous[0].PublicID != "sync-pub" {
		t.Fatalf("anonymous[0].PublicID = %q, want sync-pub", anonymous[0].PublicID)
	}
	if anonymous[0].SeriesID == nil || *anonymous[0].SeriesID != seriesID {
		t.Fatalf("anonymous[0].SeriesID = %v, want %d", anonymous[0].SeriesID, seriesID)
	}
	if anonymous[0].SeriesName == nil || *anonymous[0].SeriesName != "使命召唤" {
		t.Fatalf("anonymous[0].SeriesName = %v, want 使命召唤", anonymous[0].SeriesName)
	}

	admin, err := service.SyncAll(true)
	if err != nil {
		t.Fatalf("SyncAll(true) returned error: %v", err)
	}
	if len(admin) != 2 {
		t.Fatalf("len(admin) = %d, want 2", len(admin))
	}
}

func TestGameCatalogServiceSyncRecentRespectsWindowAndLimit(t *testing.T) {
	db := openServicesTestDB(t)
	defer func() { _ = db.Close() }()

	insertServicesTestGame(t, db, "sync-recent", "新入库", domain.GameVisibilityPublic)
	oldID := insertServicesTestGame(t, db, "sync-old", "老入库", domain.GameVisibilityPublic)
	if _, err := db.Exec(`UPDATE games SET created_at = datetime('now', '-30 days') WHERE id = ?`, oldID); err != nil {
		t.Fatalf("age old game: %v", err)
	}

	service := newServicesCatalogService(db)

	week, err := service.SyncRecent(domain.GamesRecentParams{Days: 7, Limit: 100})
	if err != nil {
		t.Fatalf("SyncRecent(7d) returned error: %v", err)
	}
	if len(week) != 1 || week[0].PublicID != "sync-recent" {
		t.Fatalf("week = %+v, want only sync-recent", week)
	}

	month, err := service.SyncRecent(domain.GamesRecentParams{Days: 40, Limit: 100})
	if err != nil {
		t.Fatalf("SyncRecent(40d) returned error: %v", err)
	}
	if len(month) != 2 {
		t.Fatalf("len(month) = %d, want 2", len(month))
	}

	limited, err := service.SyncRecent(domain.GamesRecentParams{Days: 40, Limit: 1})
	if err != nil {
		t.Fatalf("SyncRecent(40d, limit 1) returned error: %v", err)
	}
	if len(limited) != 1 || limited[0].PublicID != "sync-recent" {
		t.Fatalf("limited = %+v, want newest item only", limited)
	}
}
