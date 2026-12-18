package events

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/gin-gonic/gin"

	"sekai-master-api/internal/transport/http/handlers/shared"
)

// eventListQueryCache holds three past events with what the event list's
// filters read: 1 and 3 are idol marathons with a cute deck bonus, 2 is a
// street cheerful carnival with a cool one.
func eventListQueryCache() *fakeEventHandlerCache {
	return &fakeEventHandlerCache{
		listByEntity: map[string]map[string][]map[string]any{
			"jp": {
				"events": {
					{"id": 1, "name": "One", "eventType": "marathon", "startAt": 1000, "closedAt": 1500},
					{"id": 2, "name": "Two", "eventType": "cheerful_carnival", "startAt": 2000, "closedAt": 2500},
					{"id": 3, "name": "Three", "eventType": "marathon", "startAt": 3000, "closedAt": 3500},
				},
				"eventdeckbonuses": {
					{"id": 1, "eventId": 1, "cardAttr": "cute"},
					{"id": 2, "eventId": 2, "cardAttr": "cool"},
					{"id": 3, "eventId": 3, "cardAttr": "cute"},
				},
				"eventstories":    {{"id": 11, "eventId": 1}, {"id": 12, "eventId": 2}, {"id": 13, "eventId": 3}},
				"eventstoryunits": {{"id": 21, "eventStoryId": 11, "unit": "idol"}, {"id": 22, "eventStoryId": 12, "unit": "street"}, {"id": 23, "eventStoryId": 13, "unit": "idol"}},
			},
		},
	}
}

// newEventListQueryContext returns a request context for a GET with rawQuery
// and the recorder it answers into.
func newEventListQueryContext(rawQuery string) (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/events/jp/list?"+rawQuery, nil)
	return c, recorder
}

// eventListAnswer returns the event list's status, body, and item IDs for
// rawQuery.
func eventListAnswer(t *testing.T, handler *EventHandler, rawQuery string) (int, string, []string) {
	t.Helper()
	router := gin.New()
	router.GET("/api/v1/events/:region/list", handler.List)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/events/jp/list?"+rawQuery, nil))
	if recorder.Code != http.StatusOK {
		return recorder.Code, recorder.Body.String(), nil
	}
	var body struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal list: %v", err)
	}
	return recorder.Code, recorder.Body.String(), eventIDs(body.Items)
}

func eventIDs(records []map[string]any) []string {
	ids := make([]string, 0, len(records))
	for _, record := range records {
		ids = append(ids, shared.NormalizeAnyID(record["id"]))
	}
	return ids
}

func TestEventParseListQueryReadsTheListParameters(t *testing.T) {
	c, recorder := newEventListQueryContext("unit=idol&attr=Cute&sort_by=startAt&sort_order=desc")
	query, ok := ParseListQuery(c)
	if !ok || query == nil {
		t.Fatalf("expected the query to parse, got %d %s", recorder.Code, recorder.Body.String())
	}
	if !query.Sorted() || query.sort.Field != "startAt" || !query.sort.Descending {
		t.Fatalf("expected a descending startAt sort, got %+v", query.sort)
	}
	if !query.filters.Enabled || !reflect.DeepEqual(query.filters.Units, []string{"idol"}) || !reflect.DeepEqual(query.filters.Attrs, []string{"cute"}) {
		t.Fatalf("expected the unit and attr filters, got %+v", query.filters)
	}

	c, _ = newEventListQueryContext("")
	query, ok = ParseListQuery(c)
	if !ok || query.Sorted() || query.filters.Enabled {
		t.Fatalf("expected an empty query, got ok=%v %+v", ok, query)
	}
}

// An invalid sort answers the list's own 400.
func TestEventParseListQueryRejectsInvalidSortsAsTheList(t *testing.T) {
	handler := newReadyEventHandler(eventListQueryCache())
	for _, rawQuery := range []string{"sort_order=desc", "sort_by=id&sort_order=up"} {
		c, recorder := newEventListQueryContext(rawQuery)
		if query, ok := ParseListQuery(c); ok || query != nil {
			t.Fatalf("%s: expected a rejected query, got %+v", rawQuery, query)
		}
		listCode, listBody, _ := eventListAnswer(t, handler, rawQuery)
		if recorder.Code != http.StatusBadRequest || listCode != http.StatusBadRequest || recorder.Body.String() != listBody {
			t.Fatalf("%s: got %d %s, list %d %s", rawQuery, recorder.Code, recorder.Body.String(), listCode, listBody)
		}
	}
}

// ApplyListQuery keeps and orders the records the event list does.
func TestEventApplyListQueryFiltersAndSortsAsTheList(t *testing.T) {
	handler := newReadyEventHandler(eventListQueryCache())
	for _, test := range []struct {
		query string
		want  []string
	}{
		{query: "event_type=marathon&sort_by=startAt&sort_order=desc", want: []string{"3", "1"}},
		{query: "attr=cute&sort_by=id", want: []string{"1", "3"}},
		{query: "unit=idol&sort_by=startAt", want: []string{"1", "3"}},
		{query: "id=2,3&sort_by=id&sort_order=desc", want: []string{"3", "2"}},
	} {
		c, recorder := newEventListQueryContext(test.query)
		query, ok := ParseListQuery(c)
		if !ok {
			t.Fatalf("%s: parse failed: %s", test.query, recorder.Body.String())
		}
		records, err := handler.masterDataSync.ListAll(c.Request.Context(), "jp", "events")
		if err != nil {
			t.Fatalf("%s: list events: %v", test.query, err)
		}
		records, ok = handler.ApplyListQuery(c, query, "jp", records)
		if !ok {
			t.Fatalf("%s: apply failed: %d %s", test.query, recorder.Code, recorder.Body.String())
		}
		got := eventIDs(records)
		if !reflect.DeepEqual(got, test.want) {
			t.Fatalf("%s: got %v, want %v", test.query, got, test.want)
		}
		if _, _, listIDs := eventListAnswer(t, handler, test.query); !reflect.DeepEqual(got, listIDs) {
			t.Fatalf("%s: got %v, list %v", test.query, got, listIDs)
		}
	}
}

func TestEventApplyListQueryRejectsAnUnsortableFieldAsTheList(t *testing.T) {
	handler := newReadyEventHandler(eventListQueryCache())
	c, recorder := newEventListQueryContext("sort_by=name")
	query, ok := ParseListQuery(c)
	if !ok {
		t.Fatalf("parse failed: %s", recorder.Body.String())
	}
	if records, ok := handler.ApplyListQuery(c, query, "jp", []map[string]any{{"id": 1, "name": "One"}}); ok || records != nil {
		t.Fatalf("expected the sort to be rejected, got %v", records)
	}
	listCode, listBody, _ := eventListAnswer(t, handler, "sort_by=name")
	if recorder.Code != http.StatusBadRequest || listCode != http.StatusBadRequest || recorder.Body.String() != listBody {
		t.Fatalf("got %d %s, list %d %s", recorder.Code, recorder.Body.String(), listCode, listBody)
	}
}
