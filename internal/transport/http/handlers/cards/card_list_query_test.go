package cards

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"sekai-master-api/internal/domain/masterdata"
	"sekai-master-api/internal/transport/http/handlers/shared"
	"sekai-master-api/internal/transport/http/handlers/testutil"
	"sekai-master-api/internal/usecase"
)

// cardListQueryCache stores cards 3, 1, 2, 4 in that order, released long
// ago, with the lookups each card list filter reads.
func cardListQueryCache() *fakeCardHandlerCache {
	return &fakeCardHandlerCache{
		listByEntity: map[string][]map[string]any{
			"cards": {
				{"id": 3, "prefix": "Gamma", "releaseAt": 3000, "characterId": 21, "cardRarityType": "rarity_4", "attr": "cute", "supportUnit": "light_sound", "skillId": 2, "cardSupplyId": 1, "cardParameters": []any{map[string]any{"power": 1}}},
				{"id": 1, "prefix": "Alpha", "releaseAt": 1000, "characterId": 21, "cardRarityType": "rarity_4", "attr": "cute", "supportUnit": "none", "skillId": 1, "cardSupplyId": 1},
				{"id": 2, "prefix": "Beta", "releaseAt": 2000, "characterId": 1, "cardRarityType": "rarity_3", "attr": "cool", "supportUnit": "none", "skillId": 2, "cardSupplyId": 2},
				{"id": 4, "prefix": "Delta", "releaseAt": 4000, "characterId": 2, "cardRarityType": "rarity_4", "attr": "cute", "supportUnit": "none", "skillId": 1, "cardSupplyId": 2},
			},
			"cardrarities":      {},
			"gamecharacters":    {{"id": 1, "unit": "light_sound"}, {"id": 2, "unit": "light_sound"}, {"id": 21, "unit": "piapro"}},
			"skills":            {{"id": 1, "descriptionSpriteName": "perfect_score_up"}, {"id": 2, "descriptionSpriteName": "life_recovery"}},
			"cardsupplies":      {{"id": 1, "cardSupplyType": "normal"}, {"id": 2, "cardSupplyType": "term_limited"}},
			"another3dmvcutins": {{"id": 1, "cardId": 3}},
		},
	}
}

// newCardListQueryContext returns a request context for a GET with rawQuery
// and the recorder it answers into.
func newCardListQueryContext(rawQuery string) (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/cards/jp/list?"+rawQuery, nil)
	return c, recorder
}

// cardListAnswer returns the card list's status, body, and item IDs for
// rawQuery.
func cardListAnswer(t *testing.T, handler *CardHandler, rawQuery string) (int, string, []string) {
	t.Helper()
	router := gin.New()
	router.GET("/api/v1/cards/:region/list", handler.List)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/cards/jp/list?"+rawQuery, nil))
	if recorder.Code != http.StatusOK {
		return recorder.Code, recorder.Body.String(), nil
	}
	var body struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal list: %v", err)
	}
	return recorder.Code, recorder.Body.String(), cardRecordIDs(body.Items)
}

func cardRecordIDs(records []map[string]any) []string {
	ids := make([]string, 0, len(records))
	for _, record := range records {
		ids = append(ids, shared.NormalizeAnyID(record["id"]))
	}
	return ids
}

func TestCardParseListQueryReadsTheListParameters(t *testing.T) {
	c, recorder := newCardListQueryContext("character=21&sort_by=prefix&sort_order=desc")
	query, ok := ParseListQuery(c, SearchSupplyTypeParam)
	if !ok || query == nil {
		t.Fatalf("expected the query to parse, got %d %s", recorder.Code, recorder.Body.String())
	}
	if !query.Sorted() || query.sort.Field != "prefix" || !query.sort.Descending {
		t.Fatalf("expected a descending prefix sort, got %+v", query.sort)
	}
	if _, ok := query.filters.Characters["21"]; !ok || !query.filters.Enabled() {
		t.Fatalf("expected the character filter, got %+v", query.filters)
	}

	c, _ = newCardListQueryContext("cardType=normal&type=term_limited")
	query, ok = ParseListQuery(c, SearchSupplyTypeParam)
	if !ok || query.Sorted() {
		t.Fatalf("expected an unsorted query, got ok=%v %+v", ok, query)
	}
	if !reflect.DeepEqual(query.filters.Types, map[string]struct{}{"normal": {}}) {
		t.Fatalf("expected the supply type from cardType only, got %v", query.filters.Types)
	}
}

// An invalid value answers the list's own 400.
func TestCardParseListQueryRejectsInvalidValuesAsTheList(t *testing.T) {
	handler := newReadyCardHandler(cardListQueryCache())
	for _, rawQuery := range []string{
		"has3dmvCutIn=maybe",
		"sort_order=desc",
		"sort_by=id&sort_order=up",
	} {
		c, recorder := newCardListQueryContext(rawQuery)
		if query, ok := ParseListQuery(c, SearchSupplyTypeParam); ok || query != nil {
			t.Fatalf("%s: expected a rejected query, got %+v", rawQuery, query)
		}
		listCode, listBody, _ := cardListAnswer(t, handler, rawQuery)
		if recorder.Code != http.StatusBadRequest || listCode != http.StatusBadRequest || recorder.Body.String() != listBody {
			t.Fatalf("%s: got %d %s, list %d %s", rawQuery, recorder.Code, recorder.Body.String(), listCode, listBody)
		}
	}
}

// ApplyListQuery keeps and orders the records the card list does.
func TestCardApplyListQueryFiltersAndSortsAsTheList(t *testing.T) {
	handler := newReadyCardHandler(cardListQueryCache())
	for _, test := range []struct {
		query string
		want  []string
	}{
		{query: "character=21&rarity=rarity_4&sort_by=id", want: []string{"1", "3"}},
		{query: "unit=light_sound&sort_by=prefix&sort_order=desc", want: []string{"4", "2"}},
		{query: "skill=life_recovery&sort_by=releaseAt&sort_order=desc", want: []string{"3", "2"}},
		{query: "cardType=term_limited&sort_by=id&sort_order=desc", want: []string{"4", "2"}},
		{query: "has3dmvCutIn=true&supportUnit=light_sound", want: []string{"3"}},
		{query: "attr=cute&sort_by=id", want: []string{"1", "3", "4"}},
	} {
		c, recorder := newCardListQueryContext(test.query)
		query, ok := ParseListQuery(c, SearchSupplyTypeParam)
		if !ok {
			t.Fatalf("%s: parse failed: %s", test.query, recorder.Body.String())
		}
		records, err := handler.ListRecordsByID(c.Request.Context(), "jp", []string{"1", "2", "3", "4"})
		if err != nil {
			t.Fatalf("%s: list records: %v", test.query, err)
		}
		records, ok = handler.ApplyListQuery(c, query, "jp", records)
		if !ok {
			t.Fatalf("%s: apply failed: %d %s", test.query, recorder.Code, recorder.Body.String())
		}
		got := cardRecordIDs(records)
		if !reflect.DeepEqual(got, test.want) {
			t.Fatalf("%s: got %v, want %v", test.query, got, test.want)
		}
		listQuery := strings.Replace(test.query, SearchSupplyTypeParam+"=", "type=", 1)
		if _, _, listIDs := cardListAnswer(t, handler, listQuery); !reflect.DeepEqual(got, listIDs) {
			t.Fatalf("%s: got %v, list %v", test.query, got, listIDs)
		}
	}
}

func TestCardApplyListQueryRejectsAnUnsortableFieldAsTheList(t *testing.T) {
	handler := newReadyCardHandler(cardListQueryCache())
	c, recorder := newCardListQueryContext("sort_by=nope")
	query, ok := ParseListQuery(c, SearchSupplyTypeParam)
	if !ok {
		t.Fatalf("parse failed: %s", recorder.Body.String())
	}
	if records, ok := handler.ApplyListQuery(c, query, "jp", []map[string]any{{"id": 1}}); ok || records != nil {
		t.Fatalf("expected the sort to be rejected, got %v", records)
	}
	listCode, listBody, _ := cardListAnswer(t, handler, "sort_by=nope")
	if recorder.Code != http.StatusBadRequest || recorder.Body.String() != listBody || listCode != http.StatusBadRequest {
		t.Fatalf("got %d %s, list %d %s", recorder.Code, recorder.Body.String(), listCode, listBody)
	}
}

// A filter lookup that fails to read answers 500.
func TestCardApplyListQueryFailsWhenAFilterLookupFails(t *testing.T) {
	cache := &testutil.FailingReadCache{MasterDataCache: cardListQueryCache(), FailList: "gamecharacters"}
	statusStore := &fakeCardHandlerStatusStore{statuses: []masterdata.SyncStatus{{Region: "jp", Status: "success"}}}
	handler := NewCardHandler(usecase.NewMasterDataSyncUsecase(nil, nil, cache, statusStore, nil, 1))

	c, recorder := newCardListQueryContext("unit=light_sound")
	query, ok := ParseListQuery(c, SearchSupplyTypeParam)
	if !ok {
		t.Fatalf("parse failed: %s", recorder.Body.String())
	}
	if records, ok := handler.ApplyListQuery(c, query, "jp", []map[string]any{{"id": 1, "characterId": 1}}); ok || records != nil {
		t.Fatalf("expected the filter to fail, got %v", records)
	}
	if recorder.Code != http.StatusInternalServerError || !strings.Contains(recorder.Body.String(), `"code":"CARD_QUERY_ERROR"`) || !strings.Contains(recorder.Body.String(), "failed to filter cards") {
		t.Fatalf("expected a 500 CARD_QUERY_ERROR, got %d %s", recorder.Code, recorder.Body.String())
	}
}

// ListRecordsByID returns the list projection's rows for the IDs, in the
// projection's order, without unknown IDs or fields outside the projection.
func TestCardListRecordsByIDReturnsProjectionRowsInProjectionOrder(t *testing.T) {
	handler := newReadyCardHandler(cardListQueryCache())
	records, err := handler.ListRecordsByID(context.Background(), "jp", []string{"2", "99", "3"})
	if err != nil {
		t.Fatalf("list records: %v", err)
	}
	if got := cardRecordIDs(records); !reflect.DeepEqual(got, []string{"3", "2"}) {
		t.Fatalf("got IDs %v, want [3 2]", got)
	}
	if records[0]["prefix"] != "Gamma" || shared.NormalizeAnyID(records[1]["cardSupplyId"]) != "2" {
		t.Fatalf("expected the cards' list fields, got %v", records)
	}
	if _, ok := records[0]["cardParameters"]; ok {
		t.Fatalf("expected projection rows without cardParameters, got %v", records[0])
	}

	records, err = handler.ListRecordsByID(context.Background(), "jp", nil)
	if err != nil || len(records) != 0 {
		t.Fatalf("expected no records for no IDs, got %v, %v", records, err)
	}
}

func TestCardListRecordsByIDReturnsTheProjectionError(t *testing.T) {
	cache := &testutil.FailingReadCache{MasterDataCache: cardListQueryCache(), FailList: "cards"}
	statusStore := &fakeCardHandlerStatusStore{statuses: []masterdata.SyncStatus{{Region: "jp", Status: "success"}}}
	handler := NewCardHandler(usecase.NewMasterDataSyncUsecase(nil, nil, cache, statusStore, nil, 1))
	records, err := handler.ListRecordsByID(context.Background(), "jp", []string{"1"})
	if !errors.Is(err, testutil.ErrReadFailed) || records != nil {
		t.Fatalf("expected the projection read error, got %v, %v", records, err)
	}
}
