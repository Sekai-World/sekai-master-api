package virtuallives

import (
	"context"

	"sekai-master-api/internal/transport/http/handlers/shared"
)

// Resource box purposes of the virtual live reward kinds. Solo virtual lives
// reward the Virtual Cheer Coins spent in total: one box per threshold, and
// one surplus box per basePoint coins spent past the thresholds.
const (
	virtualLiveRewardPurpose                       = "virtual_live_reward"
	virtualLiveTotalCheerPointRewardPurpose        = "virtual_live_total_cheer_point_reward"
	virtualLiveTotalCheerPointSurplusRewardPurpose = "virtual_live_total_cheer_point_surplus_reward"
)

// virtualLiveResourceBoxes holds the resource boxes a virtual live's rewards
// reference, by purpose, then ID.
type virtualLiveResourceBoxes map[string]map[string]map[string]any

// virtualLiveRewardRecords returns a virtual live's reward records by the
// resource box purpose they reference.
func virtualLiveRewardRecords(record map[string]any) map[string][]map[string]any {
	rewards := map[string][]map[string]any{}
	for field, purpose := range map[string]string{
		"virtualLiveRewards":                virtualLiveRewardPurpose,
		"virtualLiveTotalCheerPointRewards": virtualLiveTotalCheerPointRewardPurpose,
	} {
		items, _ := record[field].([]any)
		for _, item := range items {
			if reward, ok := item.(map[string]any); ok {
				rewards[purpose] = append(rewards[purpose], reward)
			}
		}
	}
	if surplus, ok := record["virtualLiveTotalCheerPointSurplusReward"].(map[string]any); ok {
		rewards[virtualLiveTotalCheerPointSurplusRewardPurpose] = []map[string]any{surplus}
	}
	return rewards
}

// details returns the details of every box.
func (resourceBoxes virtualLiveResourceBoxes) details() []map[string]any {
	details := []map[string]any{}
	for _, boxes := range resourceBoxes {
		for _, box := range boxes {
			items, _ := box["details"].([]any)
			for _, item := range items {
				if detail, ok := item.(map[string]any); ok {
					details = append(details, detail)
				}
			}
		}
	}
	return details
}

// loadRewardResourceBoxes reads the boxes the rewards reference, by purpose
// and ID, in one composite-key read. resourceboxes IDs are not unique across
// resourceBoxPurpose, so a bare-ID lookup cannot select them. A missing box is
// left out; a read error is returned.
func (handler *VirtualLiveHandler) loadRewardResourceBoxes(ctx context.Context, region string, rewardsByPurpose map[string][]map[string]any) (virtualLiveResourceBoxes, error) {
	if handler == nil || handler.masterDataSync == nil {
		return nil, nil
	}

	type boxKey struct{ purpose, id string }
	ids := []boxKey{}
	keys := []map[string]any{}
	for purpose, rewards := range rewardsByPurpose {
		for _, reward := range rewards {
			if id := shared.NormalizeAnyID(reward["resourceBoxId"]); id != "" {
				ids = append(ids, boxKey{purpose: purpose, id: id})
				keys = append(keys, map[string]any{"id": id, "resourceBoxPurpose": purpose})
			}
		}
	}
	if len(keys) == 0 {
		return nil, nil
	}

	boxes, err := handler.masterDataSync.GetByCompositeKeys(ctx, region, "resourceboxes", keys)
	if err != nil {
		return nil, err
	}
	resourceBoxes := virtualLiveResourceBoxes{}
	for index, box := range boxes {
		if box == nil {
			continue
		}
		key := ids[index]
		if resourceBoxes[key.purpose] == nil {
			resourceBoxes[key.purpose] = map[string]map[string]any{}
		}
		resourceBoxes[key.purpose][key.id] = box
	}
	return resourceBoxes, nil
}

// prefetchRewardDetailRecords reads the items and titles the boxes' details
// name, then the titles' groups. A failed batch read leaves those lookups to
// GetByID, whose errors the enrichment returns.
func (handler *VirtualLiveHandler) prefetchRewardDetailRecords(ctx context.Context, region string, resourceBoxes virtualLiveResourceBoxes) shared.RecordLookup {
	details := resourceBoxes.details()
	idsByEntity := shared.RewardItemIDsByEntity(details)
	for _, detail := range details {
		if shared.NormalizeComparableText(detail["resourceType"]) == "honor" {
			idsByEntity["honors"] = append(idsByEntity["honors"], shared.NormalizeAnyID(detail["resourceId"]))
		}
	}
	records, err := shared.PrefetchRecords(ctx, handler.masterDataSync, region, idsByEntity)
	if err != nil {
		return handler.masterDataSync.GetByID
	}
	groupIDs := []string{}
	for _, id := range idsByEntity["honors"] {
		if honor, ok := records.Record("honors", id); ok {
			groupIDs = append(groupIDs, shared.NormalizeAnyID(honor["groupId"]))
		}
	}
	_ = records.Add(ctx, map[string][]string{"honorgroups": groupIDs})
	return records.Lookup
}

// virtualLiveRewardContext holds what a virtual live's reward expansion reads
// through: the record lookup for detail items and the reward boxes.
type virtualLiveRewardContext struct {
	lookup        shared.RecordLookup
	region        string
	resourceBoxes virtualLiveResourceBoxes
}

// buildVirtualLiveRewards copies the rewards and expands each one's resource
// box of the given purpose.
func (rewardContext virtualLiveRewardContext) buildVirtualLiveRewards(ctx context.Context, rawRewards any, purpose string) ([]map[string]any, error) {
	items, ok := rawRewards.([]any)
	if !ok {
		return []map[string]any{}, nil
	}

	rewards := make([]map[string]any, 0, len(items))
	for _, item := range items {
		rewardRecord, ok := item.(map[string]any)
		if !ok {
			continue
		}
		reward, err := rewardContext.buildVirtualLiveReward(ctx, rewardRecord, purpose)
		if err != nil {
			return nil, err
		}
		rewards = append(rewards, reward)
	}
	return rewards, nil
}

func (rewardContext virtualLiveRewardContext) buildVirtualLiveReward(ctx context.Context, rewardRecord map[string]any, purpose string) (map[string]any, error) {
	reward := make(map[string]any, len(rewardRecord)+1)
	for key, value := range rewardRecord {
		reward[key] = value
	}
	resourceBox, err := rewardContext.resolveResourceBox(ctx, rewardRecord, purpose)
	if err != nil {
		return nil, err
	}
	if resourceBox != nil {
		reward["resourceBox"] = resourceBox
	}
	return reward, nil
}

// resolveResourceBox returns the reward's resource box of the given purpose.
// The lookup is strict to the current region. There is no JP fallback: a
// missing or non-matching box keeps the reward present and the resourceBox
// absent (nil).
func (rewardContext virtualLiveRewardContext) resolveResourceBox(ctx context.Context, reward map[string]any, purpose string) (map[string]any, error) {
	resourceBoxID := shared.NormalizeAnyID(reward["resourceBoxId"])
	if resourceBoxID == "" {
		return nil, nil
	}

	resourceBox := rewardContext.resourceBoxes[purpose][resourceBoxID]
	if resourceBox == nil || !isUsableVirtualLiveRewardResourceBox(resourceBox, purpose) {
		return nil, nil
	}

	result := shared.PickFields(resourceBox, []string{"id", "resourceBoxPurpose", "resourceBoxType", "details"})
	details, _ := resourceBox["details"].([]any)
	enriched, err := rewardContext.enrichResourceBoxDetails(ctx, details)
	if err != nil {
		return nil, err
	}
	result["details"] = enriched
	return result, nil
}

func isUsableVirtualLiveRewardResourceBox(resourceBox map[string]any, purpose string) bool {
	if shared.NormalizeComparableText(resourceBox["resourceBoxPurpose"]) != purpose {
		return false
	}
	details, ok := resourceBox["details"].([]any)
	return ok && len(details) > 0
}

func (rewardContext virtualLiveRewardContext) enrichResourceBoxDetails(ctx context.Context, details []any) ([]any, error) {
	items := make([]any, 0, len(details))
	for _, item := range details {
		detailRecord, ok := item.(map[string]any)
		if !ok {
			items = append(items, item)
			continue
		}

		detail := shared.PickFields(detailRecord, []string{
			"resourceType", "resourceId", "resourceLevel", "resourceQuantity", "seq",
		})
		if rewardContext.lookup != nil {
			if err := addRewardDetailItem(ctx, rewardContext.lookup, rewardContext.region, detailRecord, detail); err != nil {
				return nil, err
			}
		}
		items = append(items, detail)
	}

	return items, nil
}

// addRewardDetailItem sets the detail's title and item display fields.
func addRewardDetailItem(ctx context.Context, lookup shared.RecordLookup, region string, detailRecord map[string]any, detail map[string]any) error {
	honor, err := shared.RewardHonor(ctx, lookup, region, detailRecord)
	if err != nil {
		return err
	}
	if honor != nil {
		detail["honor"] = honor
	}
	fields, err := shared.RewardItemFields(ctx, shared.RewardItemRecordLookup(lookup), region, detailRecord)
	if err != nil {
		return err
	}
	for key, value := range fields {
		detail[key] = value
	}
	return nil
}

// buildVirtualItemOverrideCost copies a solo virtual live's cheer item cost
// and names its cost item: costResourceName, and costResourceAssetbundleName
// when the item's icon path depends on it.
func (rewardContext virtualLiveRewardContext) buildVirtualItemOverrideCost(ctx context.Context, record map[string]any) (map[string]any, error) {
	cost := make(map[string]any, len(record)+2)
	for key, value := range record {
		cost[key] = value
	}
	if rewardContext.lookup == nil {
		return cost, nil
	}
	item, err := shared.RewardItemFields(ctx, shared.RewardItemRecordLookup(rewardContext.lookup), rewardContext.region, map[string]any{
		"resourceType": record["costResourceType"],
		"resourceId":   record["costResourceId"],
	})
	if err != nil {
		return nil, err
	}
	if name, ok := item["resourceName"]; ok {
		cost["costResourceName"] = name
	}
	if bundle, ok := item["resourceAssetbundleName"]; ok {
		cost["costResourceAssetbundleName"] = bundle
	}
	return cost, nil
}
