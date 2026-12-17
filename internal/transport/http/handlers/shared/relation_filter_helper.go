package shared

import (
	"strconv"
	"strings"

	"sekai-master-api/internal/domain/masterdata"
)

// SplitDistinctCSV returns the distinct trimmed, non-empty parts of a
// comma-separated query value, in the order they first appear.
func SplitDistinctCSV(raw string) []string {
	values := []string{}
	seen := map[string]struct{}{}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if _, duplicate := seen[part]; part == "" || duplicate {
			continue
		}
		seen[part] = struct{}{}
		values = append(values, part)
	}
	return values
}

// ParseNumericIDList returns SplitDistinctCSV's parts of raw and reports false
// when any part is not a base-10 integer.
func ParseNumericIDList(raw string) ([]string, bool) {
	values := SplitDistinctCSV(raw)
	for _, value := range values {
		if _, err := strconv.ParseInt(value, 10, 64); err != nil {
			return nil, false
		}
	}
	return values, true
}

// SingleValueLookups returns one single-field index lookup per value.
func SingleValueLookups(values []string) [][]any {
	lookups := make([][]any, 0, len(values))
	for _, value := range values {
		lookups = append(lookups, []any{value})
	}
	return lookups
}

// KeySet returns the distinct keys of keyLists.
func KeySet(keyLists [][]string) map[string]struct{} {
	keys := make(map[string]struct{})
	for _, list := range keyLists {
		for _, key := range list {
			keys[key] = struct{}{}
		}
	}
	return keys
}

// ProjectionRowsWithKeys returns the projection rows stored under keys, in
// stored order.
func ProjectionRowsWithKeys(projection *masterdata.Projection, keys map[string]struct{}) []map[string]any {
	rows := make([]map[string]any, 0, len(keys))
	for row, key := range projection.Keys {
		if _, ok := keys[key]; ok {
			rows = append(rows, projection.Row(row))
		}
	}
	return rows
}
