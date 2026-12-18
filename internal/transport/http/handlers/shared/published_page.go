package shared

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"

	"sekai-master-api/internal/domain/masterdata"
	"sekai-master-api/internal/usecase"
)

// PublishedRecordsPage returns one page of entity's records of region that
// are not spoilers, in stored order, with its pagination, as paging the
// records FilterSpoilerItemsContext keeps would. The spoiler check runs on the
// entity's list projection, which must hold every spoiler timestamp field
// its records carry (spoilerTimestampKeys); only the page's records are read.
func PublishedRecordsPage(ctx context.Context, masterDataSync *usecase.MasterDataSyncUsecase, region string, entity string, page int, pageSize int) ([]map[string]any, gin.H, error) {
	projection, err := masterDataSync.LoadProjection(ctx, region, entity)
	if err != nil {
		return nil, nil, err
	}
	rows := FilterSpoilerItemsContext(ctx, projection.Rows(), time.Now().UTC())
	pagedRows, pagination := PaginateItems(rows, page, pageSize)
	if len(pagedRows) == 0 {
		return []map[string]any{}, pagination, nil
	}

	ids := make([]string, len(pagedRows))
	for position, row := range pagedRows {
		ids[position] = masterdata.RecordID(row)
	}
	fetched, err := masterDataSync.GetByIDs(ctx, region, entity, ids)
	if err != nil {
		return nil, nil, err
	}
	records := make([]map[string]any, 0, len(fetched))
	for _, record := range fetched {
		if record != nil {
			records = append(records, record)
		}
	}
	return records, pagination, nil
}
