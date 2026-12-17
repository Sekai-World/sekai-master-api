package shared

import (
	"reflect"
	"testing"

	"sekai-master-api/internal/domain/masterdata"
)

func TestSplitDistinctCSV(t *testing.T) {
	got := SplitDistinctCSV(" normal, ,beginner,normal,, ")
	if want := []string{"normal", "beginner"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("SplitDistinctCSV = %#v, want %#v", got, want)
	}
	if got := SplitDistinctCSV(""); len(got) != 0 {
		t.Fatalf("SplitDistinctCSV(\"\") = %#v, want none", got)
	}
}

func TestParseNumericIDList(t *testing.T) {
	got, ok := ParseNumericIDList("21, 1,21,,")
	if !ok || !reflect.DeepEqual(got, []string{"21", "1"}) {
		t.Fatalf("ParseNumericIDList = %#v, %v", got, ok)
	}
	if got, ok := ParseNumericIDList("21,miku"); ok || got != nil {
		t.Fatalf("ParseNumericIDList with a name = %#v, %v; want rejection", got, ok)
	}
	if got, ok := ParseNumericIDList(" "); !ok || len(got) != 0 {
		t.Fatalf("ParseNumericIDList(blank) = %#v, %v; want no ids", got, ok)
	}
}

func TestSingleValueLookupsAndKeySet(t *testing.T) {
	if got := SingleValueLookups([]string{"1", "2"}); !reflect.DeepEqual(got, [][]any{{"1"}, {"2"}}) {
		t.Fatalf("SingleValueLookups = %#v", got)
	}
	got := KeySet([][]string{{"1", "2"}, nil, {"2", "3"}})
	want := map[string]struct{}{"1": {}, "2": {}, "3": {}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("KeySet = %#v, want %#v", got, want)
	}
}

func TestProjectionRowsWithKeysKeepsStoredOrder(t *testing.T) {
	builder := masterdata.NewProjectionBuilder("virtuallives")
	builder.Add("3", map[string]any{"id": float64(3), "name": "c"})
	builder.Add("1", map[string]any{"id": float64(1), "name": "a"})
	builder.Add("2", map[string]any{"id": float64(2), "name": "b"})
	projection := builder.Build()

	rows := ProjectionRowsWithKeys(projection, map[string]struct{}{"1": {}, "3": {}, "99": {}})
	names := make([]any, 0, len(rows))
	for _, row := range rows {
		names = append(names, row["name"])
	}
	if want := []any{"c", "a"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("ProjectionRowsWithKeys names = %#v, want %#v", names, want)
	}
	if rows := ProjectionRowsWithKeys(projection, nil); len(rows) != 0 {
		t.Fatalf("ProjectionRowsWithKeys(no keys) = %#v, want none", rows)
	}
}
