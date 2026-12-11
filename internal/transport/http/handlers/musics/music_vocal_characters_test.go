package musics

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestAggregateMusicVocalCharacterIDs(t *testing.T) {
	records := []map[string]any{
		{"musicId": 1, "characters": []any{
			map[string]any{"characterType": "game_character", "characterId": 21},
			map[string]any{"characterType": "game_character", "characterId": 2},
		}},
		{"musicId": 1, "characters": []any{
			map[string]any{"characterType": "game_character", "characterId": 21},
			map[string]any{"characterType": "outside_character", "characterId": 5},
			// A null or unknown type is not a game character.
			map[string]any{"characterType": nil, "characterId": 6},
			map[string]any{"characterType": "mystery_character", "characterId": 7},
		}},
		{"musicId": 2, "overrideCharas": []any{
			map[string]any{"characterId": 10},
		}},
		{"musicId": nil, "characters": []any{map[string]any{"characterId": 1}}},
	}

	got := aggregateMusicVocalCharacterIDs(records)
	want := map[string][]string{"1": {"2", "21"}, "2": {"10"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestCompareNumericIDsIsATotalOrder(t *testing.T) {
	want := []string{"1", "9", "10", "1a", "b"}
	for _, input := range [][]string{
		{"10", "9", "1a", "b", "1"},
		{"1a", "b", "10", "1", "9"},
		{"b", "1a", "9", "1", "10"},
	} {
		ids := slices.Clone(input)
		slices.SortFunc(ids, compareNumericIDs)
		if !slices.Equal(ids, want) {
			t.Fatalf("sorting %v: got %v, want %v", input, ids, want)
		}
	}
}

func TestMusicListItemsCarryVocalCharacterIDs(t *testing.T) {
	for _, path := range []string{
		// Paged straight from the store, and through the filter path.
		"/api/v1/musics/jp/list?spoiler=true",
		"/api/v1/musics/jp/list",
	} {
		t.Run(path, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			cache := &fakeMusicHandlerCache{
				listItems: []map[string]any{
					{"id": 1001, "title": "with vocals"},
					{"id": 1002, "title": "without vocals"},
				},
				listTotal: 2,
				listByEntity: map[string][]map[string]any{
					"musicvocals": {
						{"id": 1, "musicId": 1001, "characters": []any{
							map[string]any{"characterType": "game_character", "characterId": 21},
							map[string]any{"characterType": "outside_character", "characterId": 3},
						}},
						{"id": 2, "musicId": 1001, "characters": []any{
							map[string]any{"characterType": "game_character", "characterId": 3},
						}},
					},
				},
				hasRecords: map[string]map[string]bool{
					"jp": {"musics": true},
				},
			}

			router := gin.New()
			router.GET("/api/v1/musics/:region/list", newReadyMusicHandler(cache).List)
			resp := httptest.NewRecorder()
			router.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, path, nil))
			if resp.Code != http.StatusOK {
				t.Fatalf("expected status 200, got %d: %s", resp.Code, resp.Body.String())
			}

			var body struct {
				Items []map[string]json.RawMessage `json:"items"`
			}
			if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
				t.Fatalf("unmarshal response: %v", err)
			}
			want := []string{`["3","21"]`, `[]`}
			if len(body.Items) != len(want) {
				t.Fatalf("expected %d items, got %d", len(want), len(body.Items))
			}
			for index, item := range body.Items {
				raw, present := item["vocalCharacterIds"]
				if !present {
					t.Fatalf("item %d: vocalCharacterIds missing", index)
				}
				if string(raw) != want[index] {
					t.Fatalf("item %d: expected vocalCharacterIds %s, got %s", index, want[index], raw)
				}
				// Neither music has difficulties or tags: both stay arrays.
				for _, field := range []string{"difficulties", "tags"} {
					if string(item[field]) != `[]` {
						t.Fatalf("item %d: expected %s [], got %s", index, field, item[field])
					}
				}
			}
		})
	}
}
