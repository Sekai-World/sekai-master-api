package shared

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

type fakeIndexRecordReader struct {
	records map[string][]map[string]any
	fail    map[string]bool
	calls   []string
}

// ListByIndex answers each lookup with the entity's records whose index field
// equals the lookup value.
func (reader *fakeIndexRecordReader) ListByIndex(_ context.Context, _, entity, index string, lookups [][]any) ([][]map[string]any, error) {
	reader.calls = append(reader.calls, entity)
	if reader.fail[entity] {
		return nil, errors.New(entity + " read failed")
	}
	results := make([][]map[string]any, len(lookups))
	for position, lookup := range lookups {
		for _, record := range reader.records[entity] {
			if NormalizeAnyID(record[index]) == NormalizeAnyID(lookup[0]) {
				results[position] = append(results[position], record)
			}
		}
	}
	return results, nil
}

func eventUnitFixture() *fakeIndexRecordReader {
	return &fakeIndexRecordReader{records: map[string][]map[string]any{
		"eventstories": {
			{"id": float64(11), "eventId": float64(1)},
			{"id": float64(12), "eventId": float64(2)},
			{"id": float64(13), "eventId": float64(3)},
			{"eventId": float64(4)},
		},
		"eventstoryunits": {
			{"eventStoryId": float64(11), "unit": "piapro", "eventStoryUnitRelation": "sub"},
			{"eventStoryId": float64(11), "unit": "light_sound", "eventStoryUnitRelation": "main"},
			{"eventStoryId": float64(12), "unit": "", "eventStoryUnitRelation": "main"},
			{"eventStoryId": float64(12), "unit": "idol", "eventStoryUnitRelation": "sub"},
			{"unit": "street"},
		},
	}}
}

func TestLoadEventStoryUnitsPicksMainElseFirstUnit(t *testing.T) {
	reader := eventUnitFixture()

	got, err := LoadEventStoryUnits(context.Background(), reader, "jp", []string{"1", "2", "3", "4", "5"})
	if err != nil {
		t.Fatalf("LoadEventStoryUnits: %v", err)
	}
	want := map[string]string{"1": "light_sound", "2": "idol"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("LoadEventStoryUnits = %#v, want %#v", got, want)
	}
}

func TestLoadEventStoryUnitsSkipsReadsWithoutEventsOrStories(t *testing.T) {
	reader := eventUnitFixture()

	got, err := LoadEventStoryUnits(context.Background(), reader, "jp", nil)
	if err != nil || len(got) != 0 || len(reader.calls) != 0 {
		t.Fatalf("no events: got %#v, %v after reads %v; want no reads", got, err, reader.calls)
	}

	got, err = LoadEventStoryUnits(context.Background(), reader, "jp", []string{"4", "99"})
	if err != nil || len(got) != 0 {
		t.Fatalf("events without stories: got %#v, %v", got, err)
	}
	if !reflect.DeepEqual(reader.calls, []string{"eventstories"}) {
		t.Fatalf("events without stories read %v, want eventstories only", reader.calls)
	}
}

func TestLoadEventStoryUnitsReturnsReadErrors(t *testing.T) {
	for _, entity := range []string{"eventstories", "eventstoryunits"} {
		reader := eventUnitFixture()
		reader.fail = map[string]bool{entity: true}
		if _, err := LoadEventStoryUnits(context.Background(), reader, "jp", []string{"1"}); err == nil {
			t.Fatalf("expected the %s read error", entity)
		}
	}
}

func TestEventUnitCodePrefersStoryUnit(t *testing.T) {
	event := map[string]any{"unit": " Idol "}
	if got := EventUnitCode(event, "street"); got != "street" {
		t.Fatalf("EventUnitCode with story unit = %q", got)
	}
	if got := EventUnitCode(event, ""); got != "idol" {
		t.Fatalf("EventUnitCode without story unit = %q", got)
	}
	if got := PrimaryEventStoryUnit(nil); got != "" {
		t.Fatalf("PrimaryEventStoryUnit(nil) = %q", got)
	}
}
