package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/hao/game/internal/domain"
	"github.com/hao/game/internal/repositories"
	"github.com/hao/game/internal/services"
)

func TestWikiHandlerHistoryReturnsFormattedAdminResponse(t *testing.T) {
	t.Setenv("GIN_MODE", gin.TestMode)

	db := openGamesHandlerTestDB(t)
	defer func() { _ = db.Close() }()

	gameID := insertGamesHandlerTestGame(t, db, "wiki-history", "Wiki History", "public", "")
	firstSummary := "first edit"
	secondSummary := "second edit"
	if _, err := db.Exec(`
		INSERT INTO wiki_history (game_id, content, change_summary)
		VALUES (?, ?, ?), (?, ?, ?)
	`, gameID, "first", &firstSummary, gameID, "second", &secondSummary); err != nil {
		t.Fatalf("insert wiki history: %v", err)
	}

	service := services.NewWikiService(
		repositories.NewGamesRepository(db),
		repositories.NewWikiRepository(db),
		10,
	)
	handler := NewWikiHandler(service)

	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = httptest.NewRequest(http.MethodGet, "/api/games/wiki-history/wiki/history", nil)
	context.Params = gin.Params{{Key: "publicId", Value: "wiki-history"}}
	context.Set("is_admin", true)

	handler.History(context)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	var response struct {
		Success bool `json:"success"`
		Data    []struct {
			GameID        int64   `json:"game_id"`
			Content       string  `json:"content"`
			ChangeSummary *string `json:"change_summary"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !response.Success {
		t.Fatalf("expected success=true")
	}
	if len(response.Data) != 2 {
		t.Fatalf("len(data) = %d, want 2", len(response.Data))
	}
	if response.Data[0].GameID != gameID || response.Data[0].Content != "second" {
		t.Fatalf("data[0] = %+v, want latest history row", response.Data[0])
	}
	if response.Data[0].ChangeSummary == nil || *response.Data[0].ChangeSummary != secondSummary {
		t.Fatalf("data[0].change_summary = %v, want %q", response.Data[0].ChangeSummary, secondSummary)
	}
	if response.Data[1].Content != "first" {
		t.Fatalf("data[1] = %+v, want older history row", response.Data[1])
	}
}

func TestWikiHandlerGetReturnsNotFoundForUnknownGame(t *testing.T) {
	t.Setenv("GIN_MODE", gin.TestMode)

	db := openGamesHandlerTestDB(t)
	defer func() { _ = db.Close() }()

	service := services.NewWikiService(
		repositories.NewGamesRepository(db),
		repositories.NewWikiRepository(db),
		10,
	)
	handler := NewWikiHandler(service)

	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = httptest.NewRequest(http.MethodGet, "/api/games/missing/wiki", nil)
	context.Params = gin.Params{{Key: "publicId", Value: "missing"}}

	handler.Get(context)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNotFound)
	}
	if !strings.Contains(recorder.Body.String(), `"error":"资源不存在"`) {
		t.Fatalf("body = %s, want 资源不存在", recorder.Body.String())
	}
}

func TestWikiHandlerUpdateRejectsAnonymousBeforeResolvingGame(t *testing.T) {
	t.Setenv("GIN_MODE", gin.TestMode)

	db := openGamesHandlerTestDB(t)
	defer func() { _ = db.Close() }()

	insertGamesHandlerTestGame(t, db, "wiki-anon", "Wiki Anon", domain.GameVisibilityPrivate, "")

	service := services.NewWikiService(
		repositories.NewGamesRepository(db),
		repositories.NewWikiRepository(db),
		10,
	)
	handler := NewWikiHandler(service)

	// 匿名请求：无论游戏存在与否、可见性如何，一律 401，不做资源解析。
	for _, publicID := range []string{"wiki-anon", "does-not-exist"} {
		recorder := httptest.NewRecorder()
		context, _ := gin.CreateTestContext(recorder)
		context.Request = httptest.NewRequest(http.MethodPut, "/api/games/"+publicID+"/wiki", strings.NewReader(`{"content":"# Demo"}`))
		context.Request.Header.Set("Content-Type", "application/json")
		context.Params = gin.Params{{Key: "publicId", Value: publicID}}

		handler.Update(context)

		if recorder.Code != http.StatusUnauthorized {
			t.Fatalf("anonymous Update(%s) status = %d, want %d", publicID, recorder.Code, http.StatusUnauthorized)
		}
		if !strings.Contains(recorder.Body.String(), `"error":"需要管理员登录"`) {
			t.Fatalf("body = %s, want 需要管理员登录", recorder.Body.String())
		}
	}
}

func TestWikiHandlerUpdateRejectsInvalidJSONAfterResolvingGame(t *testing.T) {
	t.Setenv("GIN_MODE", gin.TestMode)

	db := openGamesHandlerTestDB(t)
	defer func() { _ = db.Close() }()

	gameID := insertGamesHandlerTestGame(t, db, "wiki-update", "Wiki Update", domain.GameVisibilityPublic, "")
	if gameID <= 0 {
		t.Fatalf("expected inserted game id > 0")
	}

	service := services.NewWikiService(
		repositories.NewGamesRepository(db),
		repositories.NewWikiRepository(db),
		10,
	)
	handler := NewWikiHandler(service)

	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = httptest.NewRequest(http.MethodPut, "/api/games/wiki-update/wiki", strings.NewReader("{"))
	context.Request.Header.Set("Content-Type", "application/json")
	context.Params = gin.Params{{Key: "publicId", Value: "wiki-update"}}
	context.Set("is_admin", true)

	handler.Update(context)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadRequest)
	}
	if !strings.Contains(recorder.Body.String(), `"error":"无效的 Wiki 请求"`) {
		t.Fatalf("body = %s, want 无效的 Wiki 请求", recorder.Body.String())
	}
}

func TestWikiHandlerUpdateRejectsUnknownJSONFields(t *testing.T) {
	t.Setenv("GIN_MODE", gin.TestMode)

	db := openGamesHandlerTestDB(t)
	defer func() { _ = db.Close() }()

	insertGamesHandlerTestGame(t, db, "wiki-unknown", "Wiki Unknown", domain.GameVisibilityPublic, "")

	service := services.NewWikiService(
		repositories.NewGamesRepository(db),
		repositories.NewWikiRepository(db),
		10,
	)
	handler := NewWikiHandler(service)

	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = httptest.NewRequest(http.MethodPut, "/api/games/wiki-unknown/wiki", strings.NewReader(`{"content":"# Demo","legacy":true}`))
	context.Request.Header.Set("Content-Type", "application/json")
	context.Params = gin.Params{{Key: "publicId", Value: "wiki-unknown"}}
	context.Set("is_admin", true)

	handler.Update(context)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadRequest)
	}
	if !strings.Contains(recorder.Body.String(), `"error":"无效的 Wiki 请求"`) {
		t.Fatalf("body = %s, want 无效的 Wiki 请求", recorder.Body.String())
	}
}

func TestWikiHandlerUpdatePassesSummaryThrough(t *testing.T) {
	t.Setenv("GIN_MODE", gin.TestMode)

	db := openGamesHandlerTestDB(t)
	defer func() { _ = db.Close() }()

	gameID := insertGamesHandlerTestGame(t, db, "wiki-summary", "Wiki Summary", "public", "")

	service := services.NewWikiService(
		repositories.NewGamesRepository(db),
		repositories.NewWikiRepository(db),
		10,
	)
	handler := NewWikiHandler(service)

	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = httptest.NewRequest(http.MethodPut, "/api/games/wiki-summary/wiki", strings.NewReader(`{"content":"# Demo","summary":" 简介文本 "}`))
	context.Request.Header.Set("Content-Type", "application/json")
	context.Params = gin.Params{{Key: "publicId", Value: "wiki-summary"}}
	context.Set("is_admin", true)

	handler.Update(context)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", recorder.Code, http.StatusOK, recorder.Body.String())
	}

	var row struct {
		Summary *string `db:"summary"`
	}
	if err := db.Get(&row, `SELECT summary FROM games WHERE id = ?`, gameID); err != nil {
		t.Fatalf("load summary: %v", err)
	}
	if row.Summary == nil || *row.Summary != "简介文本" {
		t.Fatalf("summary = %v, want 简介文本", row.Summary)
	}
}
