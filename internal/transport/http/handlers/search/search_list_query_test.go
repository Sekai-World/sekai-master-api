package search

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"sekai-master-api/internal/domain/masterdata"
)

// listQueryTestData names every music, card, and event with an "x", so
// q=x matches them all, and gives them what each list's filters and sorts
// read. Music 7, card 7, and event 7 are not released yet.
func listQueryTestData() map[string]map[string][]map[string]any {
	now := time.Now().UnixMilli()
	return map[string]map[string][]map[string]any{
		"jp": {
			"musics": {
				{"id": 1, "title": "Song x1", "pronunciation": "c", "composer": "Alice", "lyricist": "Bob", "arranger": "Alice", "categories": []any{"mv"}, "publishedAt": now - 9*day},
				{"id": 2, "title": "Song x2", "pronunciation": "a", "composer": "Carol", "lyricist": "Alice", "arranger": "Dan", "categories": []any{"image"}, "publishedAt": now - 3*day},
				{"id": 3, "title": "Song x3", "pronunciation": "b", "composer": "Alice", "lyricist": "Eve", "arranger": "Dan", "categories": []any{"mv", "image"}, "publishedAt": now - 3*day},
				{"id": 4, "title": "Song x4", "pronunciation": "e", "composer": "Dan", "lyricist": "Bob", "arranger": "Carol", "categories": []any{"mv"}, "publishedAt": now - 6*day},
				{"id": 5, "title": "Song x5", "pronunciation": "d", "composer": "Eve", "lyricist": "Carol", "arranger": "Alice", "categories": []any{"image"}, "publishedAt": now - 1*day},
				{"id": 7, "title": "Song x7", "pronunciation": "f", "composer": "Alice", "lyricist": "Bob", "arranger": "Alice", "categories": []any{"mv"}, "publishedAt": now + 5*day},
			},
			"musictags": {
				{"id": 1, "musicId": 1, "musicTag": "idol"},
				{"id": 2, "musicId": 2, "musicTag": "vocaloid"},
				{"id": 3, "musicId": 3, "musicTag": "idol"},
				{"id": 4, "musicId": 5, "musicTag": "idol"},
				{"id": 5, "musicId": 7, "musicTag": "idol"},
			},
			"musicdifficulties": {
				{"id": 1, "musicId": 1, "musicDifficulty": "master", "playLevel": 28},
				{"id": 2, "musicId": 2, "musicDifficulty": "master", "playLevel": 31},
				{"id": 3, "musicId": 3, "musicDifficulty": "master", "playLevel": 28},
				{"id": 4, "musicId": 4, "musicDifficulty": "master", "playLevel": 26},
				{"id": 5, "musicId": 5, "musicDifficulty": "master", "playLevel": 33},
				{"id": 6, "musicId": 3, "musicDifficulty": "append", "playLevel": 30},
				{"id": 7, "musicId": 5, "musicDifficulty": "append", "playLevel": 35},
				{"id": 8, "musicId": 7, "musicDifficulty": "master", "playLevel": 36},
			},
			"cards": {
				{"id": 1, "prefix": "Card x1", "releaseAt": now - 9*day, "characterId": 21, "cardRarityType": "rarity_4", "attr": "cute", "supportUnit": "none", "skillId": 1, "cardSupplyId": 1},
				{"id": 2, "prefix": "Card x2", "releaseAt": now - 3*day, "characterId": 1, "cardRarityType": "rarity_3", "attr": "cool", "supportUnit": "none", "skillId": 2, "cardSupplyId": 2},
				{"id": 3, "prefix": "Card x3", "releaseAt": now - 3*day, "characterId": 21, "cardRarityType": "rarity_4", "attr": "cute", "supportUnit": "light_sound", "skillId": 2, "cardSupplyId": 1},
				{"id": 4, "prefix": "A card x4", "releaseAt": now - 6*day, "characterId": 2, "cardRarityType": "rarity_4", "attr": "cute", "supportUnit": "none", "skillId": 1, "cardSupplyId": 2},
				{"id": 5, "prefix": "Card x5", "releaseAt": now - 1*day, "characterId": 21, "cardRarityType": "rarity_2", "attr": "pure", "supportUnit": "idol", "skillId": 1, "cardSupplyId": 1},
				{"id": 7, "prefix": "Card x7", "releaseAt": now + 2*day, "characterId": 21, "cardRarityType": "rarity_4", "attr": "cute", "supportUnit": "none", "skillId": 1, "cardSupplyId": 1},
			},
			"gamecharacters": {
				{"id": 1, "unit": "light_sound"},
				{"id": 2, "unit": "light_sound"},
				{"id": 21, "unit": "piapro"},
			},
			"skills":            {{"id": 1, "descriptionSpriteName": "perfect_score_up"}, {"id": 2, "descriptionSpriteName": "life_recovery"}},
			"cardsupplies":      {{"id": 1, "cardSupplyType": "normal"}, {"id": 2, "cardSupplyType": "term_limited"}},
			"another3dmvcutins": {{"id": 1, "cardId": 3}, {"id": 2, "cardId": 5}},
			"events": {
				{"id": 1, "name": "Event x1", "eventType": "marathon", "unit": "light_sound", "startAt": now - 30*day, "closedAt": now - 22*day},
				{"id": 2, "name": "Event x2", "eventType": "cheerful_carnival", "unit": "idol", "startAt": now - 20*day, "closedAt": now - 12*day},
				{"id": 3, "name": "Event x3", "eventType": "marathon", "unit": "light_sound", "startAt": now - 10*day, "closedAt": now - 2*day},
				{"id": 4, "name": "Event x4", "eventType": "world_bloom", "unit": "piapro", "startAt": now - 10*day, "closedAt": now - 1*day},
				{"id": 7, "name": "Event x7", "eventType": "marathon", "unit": "light_sound", "startAt": now + 10*day, "closedAt": now + 18*day},
			},
			"eventdeckbonuses": {
				{"id": 1, "eventId": 1, "cardAttr": "cute"},
				{"id": 2, "eventId": 2, "cardAttr": "cool"},
				{"id": 3, "eventId": 3, "cardAttr": "cute"},
				{"id": 4, "eventId": 7, "cardAttr": "cute"},
			},
		},
		"en": {
			"musics": {
				{"id": 1, "title": "Song x1", "publishedAt": now - 9*day},
				{"id": 2, "title": "Song x2", "publishedAt": now - 3*day},
				{"id": 6, "title": "Song x6", "publishedAt": now - 2*day},
				{"id": 8, "title": "Song x8", "publishedAt": now - 2*day},
			},
		},
	}
}

// searchOrderFields are the fields search orders each kind's items by,
// newest first, which the items carry too.
var searchOrderFields = map[string]string{"musics": "publishedAt", "cards": "releaseAt", "events": "startAt"}

func listQueryTestStatuses() []masterdata.SyncStatus {
	return []masterdata.SyncStatus{
		{Region: "jp", Status: "success"},
		{Region: "en", Status: "success"},
	}
}

// getJSON returns the status and body of a GET of path.
func getJSON(t *testing.T, router http.Handler, path string) (int, []byte) {
	t.Helper()
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
	return recorder.Code, recorder.Body.Bytes()
}

// With q matching every record, a search with a kind's list filters and sort
// answers what the list answers for the same parameters: the same records, as
// the same items, with the same pagination. With sort_by they are in the same
// order; without it, the search keeps them newest first.
func TestSearchWithListQueryEqualsTheList(t *testing.T) {
	router := newSearchTestRouter(listQueryTestData(), listQueryTestStatuses())
	regions := map[string]string{"en": "en"}
	cases := map[string][]url.Values{
		"musics": {
			{"tag": {"idol"}},
			{"tag": {"idol"}, "sort_by": {"masterLevel"}, "sort_order": {"desc"}},
			{"playLevel": {">=28"}, "sort_by": {"pronunciation"}},
			{"hasAppend": {"true"}, "sort_by": {"appendLevel"}, "sort_order": {"desc"}},
			{"composer": {"alice"}, "sort_by": {"publishedAt"}, "sort_order": {"asc"}},
			{"category": {"mv"}, "lyricist": {"bob,eve"}},
			{"regionLimited": {"false"}, "sort_by": {"title"}},
			{"regionLimited": {"true"}, "sort_by": {"id"}, "region": {"en"}},
			{"sort_by": {"id"}, "sort_order": {"desc"}},
			{"tag": {"idol"}, "spoiler": {"true"}, "sort_by": {"masterLevel"}},
		},
		"cards": {
			{"character": {"21"}, "rarity": {"rarity_4"}},
			{"attr": {"cute"}, "sort_by": {"prefix"}, "sort_order": {"asc"}},
			{"unit": {"light_sound"}, "sort_by": {"releaseAt"}},
			{"skill": {"perfect_score_up"}, "type": {"normal"}},
			{"has3dmvCutIn": {"true"}, "supportUnit": {"light_sound,idol"}},
			{"sort_by": {"id"}, "sort_order": {"desc"}},
			{"character": {"21"}, "spoiler": {"true"}, "sort_by": {"releaseAt"}, "sort_order": {"desc"}},
		},
		"events": {
			{"unit": {"light_sound"}},
			{"event_type": {"marathon"}, "sort_by": {"startAt"}, "sort_order": {"asc"}},
			{"attr": {"cute"}, "sort_by": {"id"}, "sort_order": {"desc"}},
			{"id": {"2,3"}},
			{"unit": {"light_sound"}, "spoiler": {"true"}, "sort_by": {"startAt"}},
		},
	}
	for kind, queries := range cases {
		for _, query := range queries {
			region := "jp"
			if query.Has("region") {
				region = regions[query.Get("region")]
				query.Del("region")
			}
			query.Set("page_size", "100")
			listCode, listBody := getJSON(t, router, "/api/v1/"+kind+"/"+region+"/list?"+query.Encode())
			var listed searchKindBody
			if err := json.Unmarshal(listBody, &listed); err != nil || listCode != http.StatusOK {
				t.Fatalf("%s list %v: status %d %s: %v", kind, query, listCode, listBody, err)
			}
			if len(listed.Items) == 0 {
				t.Fatalf("%s list %v is empty, so the case shows nothing", kind, query)
			}

			searchQuery := url.Values{"q": {"x"}, "type": {kind}}
			for key, values := range query {
				if kind == "cards" && key == "type" {
					key = "cardType"
				}
				searchQuery[key] = values
			}
			code, body := getSearch(t, router, searchPath(region, searchQuery))
			if code != http.StatusOK {
				t.Fatalf("%s search %v: status %d %v", kind, searchQuery, code, body)
			}
			searched := searchKindOf(t, body, kind)
			if !query.Has("sort_by") {
				sortNewestFirst(listed.Items, searchOrderFields[kind])
			}
			if !reflect.DeepEqual(itemIDs(searched.Items), itemIDs(listed.Items)) {
				t.Errorf("%s %v: search IDs %v, list IDs %v", kind, query, itemIDs(searched.Items), itemIDs(listed.Items))
				continue
			}
			if !reflect.DeepEqual(searched, listed) {
				t.Errorf("%s %v: search %+v, list %+v", kind, query, searched, listed)
			}
		}
	}
}

// A filter keeps only matched records, and without sort_by they stay newest
// first.
func TestSearchWithListFiltersKeepsMatchesNewestFirst(t *testing.T) {
	router := newSearchTestRouter(listQueryTestData(), listQueryTestStatuses())
	// Cards 1 and 3 of character 21 at rarity 4 are named "Card x1" and
	// "Card x3"; card 7 is not released.
	_, body := getSearch(t, router, searchPath("jp", url.Values{"q": {"card x"}, "type": {"cards"}, "character": {"21"}, "rarity": {"rarity_4"}}))
	if got := itemIDs(searchKindOf(t, body, "cards").Items); !reflect.DeepEqual(got, []float64{3, 1}) {
		t.Fatalf("cards = %v, want [3 1]", got)
	}
	// q=x matches every music; the idol tag keeps 1, 3, and 5 (7 is not
	// released).
	_, body = getSearch(t, router, searchPath("jp", url.Values{"q": {"x"}, "type": {"musics"}, "tag": {"idol"}, "page_size": {"2"}}))
	musics := searchKindOf(t, body, "musics")
	if got := itemIDs(musics.Items); !reflect.DeepEqual(got, []float64{5, 3}) {
		t.Fatalf("musics page 1 = %v, want [5 3]", got)
	}
	if musics.Pagination.Total != 3 || !musics.Pagination.HasNext {
		t.Fatalf("pagination = %+v, want 3 in total with a next page", musics.Pagination)
	}
}

func TestSearchRejectsListParametersItCannotApply(t *testing.T) {
	router := newSearchTestRouter(listQueryTestData(), listQueryTestStatuses())
	for _, test := range []struct {
		query url.Values
		want  string
	}{
		{url.Values{"q": {"x"}, "name": {"song"}}, "name is not supported"},
		{url.Values{"q": {"x"}, "type": {"musics"}, "name": {"song"}}, "name is not supported"},
		{url.Values{"q": {"x"}, "tag": {"idol"}}, "tag requires type"},
		{url.Values{"q": {"x"}, "sort_by": {"id"}}, "sort_by requires type"},
		{url.Values{"q": {"x"}, "type": {"musics"}, "rarity": {"rarity_4"}}, "rarity does not apply to type musics"},
		{url.Values{"q": {"x"}, "type": {"events"}, "cardType": {"normal"}}, "cardType does not apply to type events"},
		{url.Values{"q": {"x"}, "type": {"musics"}, "hasAppend": {"maybe"}}, "hasAppend must be a boolean"},
		{url.Values{"q": {"x"}, "type": {"musics"}, "playLevel": {"hard"}}, "INVALID_REQUEST"},
		{url.Values{"q": {"x"}, "type": {"cards"}, "has3dmvCutIn": {"maybe"}}, "has3dmvCutIn must be a boolean"},
		{url.Values{"q": {"x"}, "type": {"cards"}, "sort_by": {"nope"}}, "sort_by must be one of"},
		{url.Values{"q": {"x"}, "type": {"events"}, "sort_order": {"desc"}}, "sort_by is required when sort_order is provided"},
		{url.Values{"q": {"x"}, "type": {"events"}, "sort_by": {"name"}}, "sort_by must be one of: id, startAt"},
	} {
		code, body := getSearch(t, router, searchPath("jp", test.query))
		if code != http.StatusBadRequest || !strings.Contains(string(body["error"]), "INVALID_REQUEST") || !strings.Contains(string(body["error"]), test.want) {
			t.Errorf("%v: status %d body %v, want 400 with %q", test.query, code, body, test.want)
		}
	}
	// Blank values are not set, as in the lists.
	if code, body := getSearch(t, router, searchPath("jp", url.Values{"q": {"x"}, "tag": {" "}, "name": {""}})); code != http.StatusOK {
		t.Errorf("blank list parameters: status %d body %v, want 200", code, body)
	}
}

// The list's own validation answers an invalid value on the search with the
// list's 400.
func TestSearchListParameterErrorsMatchTheList(t *testing.T) {
	router := newSearchTestRouter(listQueryTestData(), listQueryTestStatuses())
	for kind, query := range map[string]url.Values{
		"musics": {"sort_by": {"nope"}},
		"cards":  {"has3dmvCutIn": {"maybe"}},
		"events": {"sort_by": {"name"}},
	} {
		listCode, listBody := getJSON(t, router, "/api/v1/"+kind+"/jp/list?"+query.Encode())
		searchQuery := url.Values{"q": {"x"}, "type": {kind}}
		for key, values := range query {
			searchQuery[key] = values
		}
		searchCode, searchBody := getJSON(t, router, searchPath("jp", searchQuery))
		if listCode != http.StatusBadRequest || searchCode != listCode || string(searchBody) != string(listBody) {
			t.Errorf("%s %v: search %d %s, list %d %s", kind, query, searchCode, searchBody, listCode, listBody)
		}
	}
}
