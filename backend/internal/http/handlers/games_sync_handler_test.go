package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/hao/game/internal/config"
)

func TestGamesHandlerListSyncAllRequiresAdmin(t *testing.T) {
	t.Setenv("GIN_MODE", gin.TestMode)

	db := openGamesHandlerTestDB(t)
	defer func() { _ = db.Close() }()

	insertGamesHandlerTestGame(t, db, "sync-pub", "公开游戏", "public", "")
	insertGamesHandlerTestGame(t, db, "sync-priv", "私有游戏", "private", "")
	handler := newSplitGamesHandlerForTest(config.Config{}, db)

	// 匿名：401，且不解析任何内容（私有内容不出现在响应体里）
	anonymousRecorder := httptest.NewRecorder()
	anonymousContext, _ := gin.CreateTestContext(anonymousRecorder)
	anonymousContext.Request = httptest.NewRequest(http.MethodGet, "/api/games/all", nil)
	handler.ListSyncAll(anonymousContext)
	if anonymousRecorder.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous status = %d, want %d", anonymousRecorder.Code, http.StatusUnauthorized)
	}
	if !strings.Contains(anonymousRecorder.Body.String(), "需要管理员登录") {
		t.Fatalf("anonymous body = %s, want 需要管理员登录", anonymousRecorder.Body.String())
	}

	adminRecorder := httptest.NewRecorder()
	adminContext, _ := gin.CreateTestContext(adminRecorder)
	adminContext.Request = httptest.NewRequest(http.MethodGet, "/api/games/all", nil)
	adminContext.Set("is_admin", true)
	handler.ListSyncAll(adminContext)

	ids := decodeSyncGameIDs(t, adminRecorder)
	if len(ids) != 2 {
		t.Fatalf("admin ids = %v, want 2 items", ids)
	}
}

func TestGamesHandlerListSyncRecentRequiresAdmin(t *testing.T) {
	t.Setenv("GIN_MODE", gin.TestMode)

	db := openGamesHandlerTestDB(t)
	defer func() { _ = db.Close() }()

	insertGamesHandlerTestGame(t, db, "sync-recent", "新入库", "public", "")
	oldID := insertGamesHandlerTestGame(t, db, "sync-old", "老入库", "public", "")
	if _, err := db.Exec(`UPDATE games SET created_at = datetime('now', '-30 days') WHERE id = ?`, oldID); err != nil {
		t.Fatalf("age old game: %v", err)
	}
	handler := newSplitGamesHandlerForTest(config.Config{}, db)

	// 匿名：401，先于参数解析（非法参数下也是 401 而不是 400）
	anonymousRecorder := httptest.NewRecorder()
	anonymousContext, _ := gin.CreateTestContext(anonymousRecorder)
	anonymousContext.Request = httptest.NewRequest(http.MethodGet, "/api/games/recent?days=abc", nil)
	handler.ListSyncRecent(anonymousContext)
	if anonymousRecorder.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous status = %d, want %d", anonymousRecorder.Code, http.StatusUnauthorized)
	}

	week := listSyncRecentIDs(t, handler, "/api/games/recent?days=7")
	if len(week) != 1 || week[0] != "sync-recent" {
		t.Fatalf("week = %v, want [sync-recent]", week)
	}

	month := listSyncRecentIDs(t, handler, "/api/games/recent?days=40")
	if len(month) != 2 {
		t.Fatalf("month = %v, want 2 items", month)
	}

	badRecorder := httptest.NewRecorder()
	badContext, _ := gin.CreateTestContext(badRecorder)
	badContext.Request = httptest.NewRequest(http.MethodGet, "/api/games/recent?days=abc", nil)
	badContext.Set("is_admin", true)
	handler.ListSyncRecent(badContext)
	if badRecorder.Code != http.StatusBadRequest {
		t.Fatalf("bad days status = %d, want %d", badRecorder.Code, http.StatusBadRequest)
	}
	if !strings.Contains(badRecorder.Body.String(), "无效的游戏查询参数") {
		t.Fatalf("body = %s, want 无效的游戏查询参数", badRecorder.Body.String())
	}
}

func listSyncRecentIDs(t *testing.T, handler *GamesHandler, url string) []string {
	t.Helper()

	recorder := httptest.NewRecorder()
	context, _ := gin.CreateTestContext(recorder)
	context.Request = httptest.NewRequest(http.MethodGet, url, nil)
	context.Set("is_admin", true)
	handler.ListSyncRecent(context)

	return decodeSyncGameIDs(t, recorder)
}

func decodeSyncGameIDs(t *testing.T, recorder *httptest.ResponseRecorder) []string {
	t.Helper()

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", recorder.Code, http.StatusOK, recorder.Body.String())
	}

	var response struct {
		Success bool `json:"success"`
		Data    []struct {
			PublicID string `json:"public_id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !response.Success {
		t.Fatalf("expected success=true")
	}

	ids := make([]string, 0, len(response.Data))
	for _, item := range response.Data {
		ids = append(ids, item.PublicID)
	}
	return ids
}
