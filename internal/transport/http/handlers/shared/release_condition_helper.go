package shared

import (
	"context"
	"fmt"
	"strings"

	"go.opentelemetry.io/otel/attribute"

	"sekai-master-api/internal/tracing"
	"sekai-master-api/internal/usecase"
)

// BuildRecordsWithReleaseCondition expands releaseConditionId on every
// record, in order. A failed condition read fails the whole expansion, so a
// response never omits a condition it could not read.
func BuildRecordsWithReleaseCondition(
	ctx context.Context,
	masterDataSync *usecase.MasterDataSyncUsecase,
	region string,
	records []map[string]any,
) ([]map[string]any, error) {
	items := make([]map[string]any, 0, len(records))
	for _, record := range records {
		item, err := BuildRecordWithReleaseConditionResult(ctx, masterDataSync, region, record)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

func BuildRecordWithReleaseConditionResult(
	ctx context.Context,
	masterDataSync *usecase.MasterDataSyncUsecase,
	region string,
	record map[string]any,
) (map[string]any, error) {
	var lookup RecordLookup
	if masterDataSync != nil {
		lookup = masterDataSync.GetByID
	}
	return BuildRecordWithReleaseConditionLookup(ctx, lookup, region, record)
}

// BuildRecordWithReleaseConditionLookup expands releaseConditionId like
// BuildRecordWithReleaseConditionResult, reading the condition through lookup
// (for example a PrefetchedRecords), or leaving it null when lookup is nil.
func BuildRecordWithReleaseConditionLookup(
	ctx context.Context,
	lookup RecordLookup,
	region string,
	record map[string]any,
) (map[string]any, error) {
	ctx, span := tracing.StartSpan(ctx, "master_data.expand_release_condition", attribute.String("region", strings.ToLower(strings.TrimSpace(region))))
	var spanErr error
	defer func() {
		tracing.EndSpan(span, spanErr)
	}()

	if record == nil {
		return map[string]any{}, nil
	}

	result := make(map[string]any, len(record))
	for key, value := range record {
		result[key] = value
	}

	rawReleaseConditionID, hasReleaseConditionID := result["releaseConditionId"]
	if !hasReleaseConditionID {
		span.SetAttributes(attribute.Bool("release_condition.present", false))
		return result, nil
	}

	delete(result, "releaseConditionId")
	span.SetAttributes(attribute.Bool("release_condition.present", true))

	releaseConditionLookupID := NormalizeAnyID(rawReleaseConditionID)
	if lookup == nil || releaseConditionLookupID == "" {
		result["releaseCondition"] = nil
		return result, nil
	}

	releaseCondition, found, err := lookup(ctx, region, "releaseconditions", releaseConditionLookupID)
	if err != nil {
		spanErr = err
		span.SetAttributes(attribute.Bool("release_condition.found", false))
		return nil, fmt.Errorf("get release condition %s: %w", releaseConditionLookupID, err)
	}
	if !found {
		span.SetAttributes(attribute.Bool("release_condition.found", false))
		result["releaseCondition"] = nil
		return result, nil
	}

	span.SetAttributes(attribute.Bool("release_condition.found", true))
	result["releaseCondition"] = releaseCondition
	return result, nil
}
