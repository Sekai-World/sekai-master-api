package gamenews

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"sekai-master-api/internal/transport/http/cachehint"
)

func TestFilterCurrentGameNewsReportsTheNextChange(t *testing.T) {
	now := time.UnixMilli(1_700_000_000_000).UTC()
	at := func(d time.Duration) int64 { return now.Add(d).UnixMilli() }
	for _, tt := range []struct {
		name    string
		records []map[string]any
		kept    int
		want    time.Time
	}{
		{name: "a future item starts first", records: []map[string]any{
			{"id": 1, "startAt": at(-time.Hour), "endAt": at(3 * time.Hour)},
			{"id": 2, "startAt": at(2 * time.Hour)},
		}, kept: 1, want: now.Add(2 * time.Hour)},
		{name: "a kept item ends first", records: []map[string]any{
			{"id": 1, "startAt": at(-time.Hour), "endAt": at(time.Hour)},
			{"id": 2, "startAt": at(2 * time.Hour)},
		}, kept: 1, want: now.Add(time.Hour)},
		{name: "ended and inverted items never change", records: []map[string]any{
			{"id": 1, "startAt": at(-2 * time.Hour), "endAt": at(-time.Hour)},
			{"id": 2, "startAt": at(time.Hour), "endAt": at(time.Minute)},
			{"id": 3, "startAt": at(-time.Hour), "endAt": nil},
			{"id": 4, "startAt": at(30 * time.Minute), "endAt": at(2 * time.Hour)},
		}, kept: 1, want: now.Add(30 * time.Minute)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, hint := cachehint.WithHint(context.Background())
			if kept := filterCurrentGameNews(ctx, tt.records, now); len(kept) != tt.kept {
				t.Fatalf("kept %d items, want %d", len(kept), tt.kept)
			}
			if until, ok := hint.Until(); !ok || !until.Equal(tt.want) {
				t.Fatalf("reported %v %t, want %v", until, ok, tt.want)
			}
		})
	}

	ctx, hint := cachehint.WithHint(context.Background())
	filterCurrentGameNews(ctx, []map[string]any{{"id": 1, "startAt": at(-time.Hour)}}, now)
	if until, ok := hint.Until(); ok {
		t.Fatalf("an open-ended current item reported %v, want nothing", until)
	}
}

func TestGameNewsListReportsWhenItsAnswerChanges(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Now().UTC()
	endAt := now.Add(time.Hour).Truncate(time.Millisecond)
	cache := &fakeGameNewsCache{hasRecords: true, records: []map[string]any{
		{"id": 1, "startAt": float64(now.Add(-time.Hour).UnixMilli()), "endAt": float64(endAt.UnixMilli())},
		{"id": 2, "startAt": float64(now.Add(2 * time.Hour).UnixMilli())},
	}}
	var hint *cachehint.Hint
	router := gin.New()
	router.GET("/api/v1/game-news/:region/list", func(c *gin.Context) {
		ctx, captured := cachehint.WithHint(c.Request.Context())
		c.Request = c.Request.WithContext(ctx)
		hint = captured
		c.Next()
	}, newReadyGameNewsHandler(cache).List)

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/game-news/jp/list", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status %d: %s", response.Code, response.Body.String())
	}
	if until, ok := hint.Until(); !ok || !until.Equal(endAt) {
		t.Fatalf("reported %v %t, want the current item's end %v", until, ok, endAt)
	}
}
