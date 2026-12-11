package musics

import (
	"reflect"
	"testing"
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
