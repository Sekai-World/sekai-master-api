package shared

import (
	"context"
	"slices"
)

// IndexRecordReader reads records through the relation indexes, like
// usecase.MasterDataSyncUsecase.ListByIndex.
type IndexRecordReader interface {
	ListByIndex(ctx context.Context, region string, entity string, index string, lookups [][]any) ([][]map[string]any, error)
}

// LoadEventStoryUnits returns, per event ID, the primary unit of the event's
// story (see PrimaryEventStoryUnit), read through the eventstories eventId and
// eventstoryunits eventStoryId indexes. Events whose story has no unit rows are
// absent.
func LoadEventStoryUnits(ctx context.Context, reader IndexRecordReader, region string, eventIDs []string) (map[string]string, error) {
	result := make(map[string]string, len(eventIDs))
	if len(eventIDs) == 0 {
		return result, nil
	}

	eventLookups := make([][]any, 0, len(eventIDs))
	for _, eventID := range eventIDs {
		eventLookups = append(eventLookups, []any{eventID})
	}
	stories, err := reader.ListByIndex(ctx, region, "eventstories", "eventId", eventLookups)
	if err != nil {
		return nil, err
	}
	storyByEventID := make(map[string]string, len(eventIDs))
	storyLookups := make([][]any, 0, len(eventIDs))
	for _, story := range slices.Concat(stories...) {
		storyID := NormalizeAnyID(story["id"])
		if storyID == "" {
			continue
		}
		if eventID := NormalizeAnyID(story["eventId"]); eventID != "" {
			storyByEventID[eventID] = storyID
		}
		storyLookups = append(storyLookups, []any{storyID})
	}
	if len(storyLookups) == 0 {
		return result, nil
	}

	units, err := reader.ListByIndex(ctx, region, "eventstoryunits", "eventStoryId", storyLookups)
	if err != nil {
		return nil, err
	}
	unitsByStoryID := make(map[string][]map[string]any, len(storyLookups))
	for _, unit := range slices.Concat(units...) {
		if storyID := NormalizeAnyID(unit["eventStoryId"]); storyID != "" {
			unitsByStoryID[storyID] = append(unitsByStoryID[storyID], unit)
		}
	}
	for eventID, storyID := range storyByEventID {
		if unit := PrimaryEventStoryUnit(unitsByStoryID[storyID]); unit != "" {
			result[eventID] = unit
		}
	}
	return result, nil
}

// PrimaryEventStoryUnit picks the main unit of an event story's unit rows: the
// row marked main, else the first row with a unit, else "".
func PrimaryEventStoryUnit(records []map[string]any) string {
	var fallback string
	for _, record := range records {
		unit := NormalizeComparableText(record["unit"])
		if unit == "" {
			continue
		}
		if fallback == "" {
			fallback = unit
		}
		if NormalizeComparableText(record["eventStoryUnitRelation"]) == "main" {
			return unit
		}
	}

	return fallback
}

// EventUnitCode returns an event's unit as the events list reports it: its
// story's primary unit, else the event's own unit field.
func EventUnitCode(event map[string]any, storyUnit string) string {
	if storyUnit != "" {
		return storyUnit
	}
	return NormalizeComparableText(event["unit"])
}
