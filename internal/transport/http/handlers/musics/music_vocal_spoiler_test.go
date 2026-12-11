package musics

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"sekai-master-api/internal/transport/http/cachehint"
)

func TestFilterPublishedMusicVocalsReportsTheFirstReveal(t *testing.T) {
	now := time.UnixMilli(1_700_000_000_000).UTC()
	vocals := []map[string]any{
		{"id": 1, "archivePublishedAt": now.Add(-time.Hour).UnixMilli()},
		{"id": 2, "archivePublishedAt": now.Add(3 * time.Hour).UnixMilli()},
		{"id": 3},
		{"id": 4, "archivePublishedAt": now.Add(2 * time.Hour).UnixMilli()},
		// Epoch seconds count as well.
		{"id": 5, "archivePublishedAt": now.Add(4 * time.Hour).Unix()},
		{"id": 6, "archivePublishedAt": now.Add(-time.Hour).Unix()},
	}

	ctx, hint := cachehint.WithHint(context.Background())
	published := filterPublishedMusicVocals(ctx, vocals, now)

	ids := []any{}
	for _, vocal := range published {
		ids = append(ids, vocal["id"])
	}
	if !slices.Equal(ids, []any{1, 3, 6}) {
		t.Fatalf("published = %v, want ids 1, 3 and 6", ids)
	}
	until, ok := hint.Until()
	if !ok || !until.Equal(now.Add(2*time.Hour)) {
		t.Fatalf("reported %v %t, want the reveal of vocal 4 at +2h", until, ok)
	}

	ctx, hint = cachehint.WithHint(context.Background())
	filterPublishedMusicVocals(ctx, vocals[:1], now)
	if _, ok := hint.Until(); ok {
		t.Fatal("expected no reported change when no vocal is hidden")
	}
}

// vocalSpoilerMusicCache holds music 1001, already published, with a
// published vocal (game character 21), a vocal without archivePublishedAt
// (game character 5), and a vocal published tomorrow (game character 3), like
// an Another Vocal added to an existing song.
func vocalSpoilerMusicCache() *fakeMusicHandlerCache {
	now := time.Now().UTC()
	music := map[string]any{"id": 1001, "title": "published", "publishedAt": now.Add(-48 * time.Hour).UnixMilli()}
	vocal := func(id, characterID int, publishedAt *time.Time) map[string]any {
		record := map[string]any{"id": id, "musicId": 1001, "characters": []any{
			map[string]any{"characterType": "game_character", "characterId": characterID},
		}}
		if publishedAt != nil {
			record["archivePublishedAt"] = publishedAt.UnixMilli()
		}
		return record
	}
	past := now.Add(-24 * time.Hour)
	future := now.Add(24 * time.Hour)
	return &fakeMusicHandlerCache{
		byID: map[string]map[string]map[string]map[string]any{
			"jp": {"musics": {"1001": music}},
		},
		listItems: []map[string]any{music},
		listTotal: 1,
		listByEntity: map[string][]map[string]any{
			"musicvocals": {vocal(1, 21, &past), vocal(2, 3, &future), vocal(3, 5, nil)},
		},
	}
}

func newVocalSpoilerRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	handler := newReadyMusicHandler(vocalSpoilerMusicCache())
	router := gin.New()
	router.GET("/api/v1/musics/:region/list", handler.List)
	router.GET("/api/v1/musics/:region/:id/vocals", handler.VocalsByID)
	router.GET("/api/v1/musics/:region/:id/detail", handler.DetailByID)
	return router
}

func vocalIDs(t *testing.T, raw any) []float64 {
	t.Helper()
	items, ok := raw.([]any)
	if !ok {
		t.Fatalf("expected a vocal array, got %T", raw)
	}
	ids := make([]float64, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.(map[string]any)["id"].(float64))
	}
	return ids
}

func TestMusicVocalsHideUnpublishedVocalsUnlessSpoiler(t *testing.T) {
	router := newVocalSpoilerRouter()
	for _, test := range []struct {
		name  string
		path  string
		read  func(t *testing.T, body map[string]any) any
		check func(t *testing.T, got any)
	}{
		{"list", "/api/v1/musics/jp/list", listVocalCharacterIDs, wantJSON(`["5","21"]`)},
		{"list spoiler", "/api/v1/musics/jp/list?spoiler=true", listVocalCharacterIDs, wantJSON(`["3","5","21"]`)},
		{"vocals", "/api/v1/musics/jp/1001/vocals", bodyField("items"), wantVocalIDs(1, 3)},
		{"vocals spoiler", "/api/v1/musics/jp/1001/vocals?spoiler=true", bodyField("items"), wantVocalIDs(1, 2, 3)},
		{"detail", "/api/v1/musics/jp/1001/detail", bodyField("vocals"), wantVocalIDs(1, 3)},
		{"detail spoiler", "/api/v1/musics/jp/1001/detail?spoiler=true", bodyField("vocals"), wantVocalIDs(1, 2, 3)},
	} {
		t.Run(test.name, func(t *testing.T) {
			body := decodeMusicOK(t, doMusicGet(router, test.path))
			test.check(t, test.read(t, body))
		})
	}
}

func TestMusicVocalsOfAnUnpublishedMusicStillAnswer(t *testing.T) {
	cache := vocalSpoilerMusicCache()
	cache.byID["jp"]["musics"]["1001"]["publishedAt"] = time.Now().Add(72 * time.Hour).UnixMilli()
	gin.SetMode(gin.TestMode)
	handler := newReadyMusicHandler(cache)
	router := gin.New()
	router.GET("/api/v1/musics/:region/:id/vocals", handler.VocalsByID)
	router.GET("/api/v1/musics/:region/:id/detail", handler.DetailByID)

	// Only the unpublished vocal is hidden; the music itself still answers.
	wantVocalIDs(1, 3)(t, decodeMusicOK(t, doMusicGet(router, "/api/v1/musics/jp/1001/vocals"))["items"])
	detail := decodeMusicOK(t, doMusicGet(router, "/api/v1/musics/jp/1001/detail"))
	wantVocalIDs(1, 3)(t, detail["vocals"])
}

func TestMusicVocalsRejectAnInvalidSpoilerOption(t *testing.T) {
	router := newVocalSpoilerRouter()
	for _, path := range []string{
		"/api/v1/musics/jp/1001/vocals?spoiler=maybe",
		"/api/v1/musics/jp/1001/detail?spoiler=maybe",
	} {
		if resp := doMusicGet(router, path); resp.Code != http.StatusBadRequest {
			t.Fatalf("%s: expected status 400, got %d", path, resp.Code)
		}
	}
}

func listVocalCharacterIDs(t *testing.T, body map[string]any) any {
	t.Helper()
	items, ok := body["items"].([]any)
	if !ok || len(items) != 1 {
		t.Fatalf("expected one list item, got %v", body["items"])
	}
	return items[0].(map[string]any)["vocalCharacterIds"]
}

func bodyField(field string) func(t *testing.T, body map[string]any) any {
	return func(_ *testing.T, body map[string]any) any { return body[field] }
}

func wantJSON(want string) func(t *testing.T, got any) {
	return func(t *testing.T, got any) {
		t.Helper()
		encoded, err := json.Marshal(got)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		if string(encoded) != want {
			t.Fatalf("got %s, want %s", encoded, want)
		}
	}
}

func wantVocalIDs(want ...float64) func(t *testing.T, got any) {
	return func(t *testing.T, got any) {
		t.Helper()
		if ids := vocalIDs(t, got); !slices.Equal(ids, want) {
			t.Fatalf("vocal ids = %v, want %v", ids, want)
		}
	}
}
