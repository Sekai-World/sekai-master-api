package shared

import (
	"time"

	"sekai-master-api/internal/domain/masterdata"
)

type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type ErrorResponse struct {
	Error ErrorBody `json:"error"`
}

type HealthResponse struct {
	Status   string `json:"status"`
	Database string `json:"database"`
}

type RegionAvailabilityResponse struct {
	Regions []string `json:"regions"`
}

type MusicRegionAvailabilityResponse struct {
	Regions []string `json:"regions" binding:"required"`
	// True when JP is successfully synced and holds musics but has no record
	// with this ID while another successfully synced region has it (an
	// overseas-only song); false otherwise, including an ID no region has;
	// null while JP is not successfully synced or holds no musics.
	RegionLimited *bool `json:"regionLimited" binding:"required" extensions:"x-nullable"`
}

type MasterDataVersionsResponse struct {
	AppVersion   string `json:"appVersion,omitempty" example:"3.2.1"`
	DataVersion  string `json:"dataVersion,omitempty" example:"3.2.1.10"`
	AssetVersion string `json:"assetVersion,omitempty" example:"3.2.1.10"`
	CdnVersion   *int   `json:"cdnVersion,omitempty" example:"2"`
}

type MasterDataVersionsByRegionResponse map[string]MasterDataVersionsResponse

type GitHubWebhookResponse struct {
	Status string `json:"status" example:"accepted"`
	Reason string `json:"reason,omitempty" example:"unsupported_event"`
	Region string `json:"region,omitempty" example:"jp"`
}

type GenericObjectResponse map[string]any

type GenericItemsResponse struct {
	Items []any `json:"items"`
}

type RecordItemsResponse struct {
	Items []map[string]any `json:"items"`
}

type GenericRecordListResponse struct {
	Items      []map[string]any   `json:"items"`
	Pagination PaginationResponse `json:"pagination"`
}

type MysekaiPhotoDecorationResponse struct {
	ID              int64  `json:"id"`
	Seq             int64  `json:"seq"`
	Name            string `json:"name"`
	Description     string `json:"description"`
	AssetbundleName string `json:"assetbundleName"`
}

type MysekaiPhotoDecorationListResponse struct {
	Items      []MysekaiPhotoDecorationResponse `json:"items"`
	Pagination PaginationResponse               `json:"pagination"`
}

type ComicResponse struct {
	ID              int64  `json:"id"`
	Title           string `json:"title"`
	AssetbundleName string `json:"assetbundleName"`
	FromUserRank    *int64 `json:"fromUserRank,omitempty"`
	ToUserRank      *int64 `json:"toUserRank,omitempty"`
}

type ComicListResponse struct {
	Items      []ComicResponse    `json:"items"`
	Pagination PaginationResponse `json:"pagination"`
}

type BoostResponse struct {
	ID             *int64 `json:"id,omitempty"`
	CostBoost      int64  `json:"costBoost"`
	EventPointRate int64  `json:"eventPointRate"`
	IsEventOnly    *bool  `json:"isEventOnly,omitempty"`
	ExpRate        *int64 `json:"expRate,omitempty"`
	RewardRate     *int64 `json:"rewardRate,omitempty"`
	LivePointRate  *int64 `json:"livePointRate,omitempty"`
	BondsExpRate   *int64 `json:"bondsExpRate,omitempty"`
}

type BoostListResponse struct {
	Items      []BoostResponse    `json:"items"`
	Pagination PaginationResponse `json:"pagination"`
}

// MasterLessonResponse is what one master rank of a card rarity adds to each
// of a card's three stats. A card's bonus at master rank N is the sum of its
// rarity's rows from 1 to N.
type MasterLessonResponse struct {
	CardRarityType   string `json:"cardRarityType"`
	MasterRank       int64  `json:"masterRank"`
	Power1BonusFixed int64  `json:"power1BonusFixed"`
	Power2BonusFixed int64  `json:"power2BonusFixed"`
	Power3BonusFixed int64  `json:"power3BonusFixed"`
	CharacterRankExp *int64 `json:"characterRankExp,omitempty"`
}

type MasterLessonListResponse struct {
	Items      []MasterLessonResponse `json:"items"`
	Pagination PaginationResponse     `json:"pagination"`
}

type Costume2DResponse struct {
	ID                    int64   `json:"id"`
	Character2DID         *int64  `json:"character2dId,omitempty"`
	Costume2DGroupID      *int64  `json:"costume2dGroupId,omitempty"`
	Live2DAssetbundleName *string `json:"live2dAssetbundleName,omitempty"`
	SpineAssetbundleName  *string `json:"spineAssetbundleName,omitempty"`
	FromMmddhh            string  `json:"fromMmddhh"`
	ToMmddhh              string  `json:"toMmddhh"`
}

type Costume2DListResponse struct {
	Items      []Costume2DResponse `json:"items"`
	Pagination PaginationResponse  `json:"pagination"`
}

type HonorLevelResponse struct {
	HonorID         *int64   `json:"honorId,omitempty"`
	Level           *int64   `json:"level,omitempty"`
	Bonus           *float64 `json:"bonus,omitempty"`
	Description     *string  `json:"description,omitempty"`
	HonorRarity     *string  `json:"honorRarity,omitempty"`
	AssetbundleName *string  `json:"assetbundleName,omitempty"`
}

type HonorGroupResponse struct {
	ID                        *int64  `json:"id,omitempty"`
	Name                      *string `json:"name,omitempty"`
	HonorType                 *string `json:"honorType,omitempty"`
	BackgroundAssetbundleName *string `json:"backgroundAssetbundleName,omitempty"`
	FrameName                 *string `json:"frameName,omitempty"`
}

type HonorObjectResponse struct {
	ID               int64                `json:"id"`
	Seq              int64                `json:"seq"`
	GroupID          int64                `json:"groupId"`
	Name             string               `json:"name"`
	HonorRarity      string               `json:"honorRarity"`
	HonorMissionType *string              `json:"honorMissionType,omitempty"`
	HonorType        *string              `json:"honorType,omitempty"`
	AssetbundleName  string               `json:"assetbundleName"`
	Levels           []HonorLevelResponse `json:"levels"`
	Group            *HonorGroupResponse  `json:"group,omitempty"`
}

type HonorListResponse struct {
	Items      []HonorObjectResponse `json:"items"`
	Pagination PaginationResponse    `json:"pagination"`
}

type HonorGroupObjectResponse struct {
	ID                        int64                 `json:"id" binding:"required"`
	Name                      *string               `json:"name,omitempty"`
	HonorType                 *string               `json:"honorType,omitempty"`
	BackgroundAssetbundleName *string               `json:"backgroundAssetbundleName,omitempty"`
	FrameName                 *string               `json:"frameName,omitempty"`
	Honors                    []HonorObjectResponse `json:"honors"`
}

type HonorGroupListResponse struct {
	Items               []HonorGroupObjectResponse `json:"items"`
	AvailableHonorTypes []string                   `json:"availableHonorTypes"`
	Pagination          PaginationResponse         `json:"pagination"`
}

type Costume3DObjectResponse struct {
	ID              int64   `json:"id"`
	GroupID         *int64  `json:"groupId,omitempty"`
	ColorID         *int64  `json:"colorId,omitempty"`
	PartType        *string `json:"partType,omitempty"`
	Seq             *int64  `json:"seq,omitempty"`
	Name            *string `json:"name,omitempty"`
	Designer        *string `json:"designer,omitempty"`
	CharacterID     *int64  `json:"characterId,omitempty"`
	Rarity          *string `json:"rarity,omitempty"`
	Type            *string `json:"type,omitempty"`
	AssetbundleName *string `json:"assetbundleName,omitempty"`
	PublishedAt     *int64  `json:"publishedAt,omitempty"`
}

type Costume3DListResponse struct {
	Items      []Costume3DObjectResponse `json:"items"`
	Pagination PaginationResponse        `json:"pagination"`
}

// Costume3DOutfitResponse is one outfit: the costumes of one name across every
// character who has it. ID is its lowest costume ID.
type Costume3DOutfitResponse struct {
	ID                       int64    `json:"id"`
	Name                     *string  `json:"name,omitempty"`
	Designer                 *string  `json:"designer,omitempty"`
	Rarity                   *string  `json:"rarity,omitempty"`
	Type                     *string  `json:"type,omitempty"`
	CharacterIDs             []int64  `json:"characterIds"`
	ColorIDs                 []int64  `json:"colorIds"`
	PartTypes                []string `json:"partTypes"`
	ThumbnailAssetbundleName *string  `json:"thumbnailAssetbundleName,omitempty"`
	PublishedAt              *int64   `json:"publishedAt,omitempty"`
}

type Costume3DOutfitListResponse struct {
	Items      []Costume3DOutfitResponse `json:"items"`
	Pagination PaginationResponse        `json:"pagination"`
}

type Costume3DOutfitColorResponse struct {
	ID   int64   `json:"id"`
	Name *string `json:"name,omitempty"`
}

type Costume3DOutfitCostumeResponse struct {
	ID                       int64   `json:"id"`
	GroupID                  *int64  `json:"groupId,omitempty"`
	ColorID                  *int64  `json:"colorId,omitempty"`
	PartType                 *string `json:"partType,omitempty"`
	CharacterID              *int64  `json:"characterId,omitempty"`
	ThumbnailAssetbundleName *string `json:"thumbnailAssetbundleName,omitempty"`
	HowToObtain              *string `json:"howToObtain,omitempty"`
}

type Costume3DOutfitDetailResponse struct {
	Costume3DOutfitResponse
	Colors   []Costume3DOutfitColorResponse   `json:"colors"`
	Costumes []Costume3DOutfitCostumeResponse `json:"costumes"`
}

type MissionRewardResponse struct {
	ID                 *int64                      `json:"id,omitempty"`
	MissionType        *string                     `json:"missionType,omitempty"`
	MissionID          *int64                      `json:"missionId,omitempty"`
	Seq                *int64                      `json:"seq,omitempty"`
	ResourceBoxID      *int64                      `json:"resourceBoxId,omitempty"`
	ResourceBoxPurpose *string                     `json:"resourceBoxPurpose,omitempty"`
	ResourceBoxIDs     []int64                     `json:"resourceBoxIds,omitempty"`
	ResourceType       *string                     `json:"resourceType,omitempty"`
	ResourceID         *int64                      `json:"resourceId,omitempty"`
	ResourceLevel      *int64                      `json:"resourceLevel,omitempty"`
	ResourceQuantity   *int64                      `json:"resourceQuantity,omitempty"`
	Status             string                      `json:"status"`
	ResourceBox        *MissionResourceBoxResponse `json:"resourceBox,omitempty"`
}

type MissionResourceBoxResponse struct {
	ID                 *int64                             `json:"id,omitempty"`
	ResourceBoxPurpose *string                            `json:"resourceBoxPurpose,omitempty"`
	ResourceBoxType    *string                            `json:"resourceBoxType,omitempty"`
	Details            []MissionResourceBoxDetailResponse `json:"details,omitempty"`
}

type MissionResourceBoxDetailResponse struct {
	ResourceBoxPurpose *string `json:"resourceBoxPurpose,omitempty"`
	ResourceBoxID      *int64  `json:"resourceBoxId,omitempty"`
	Seq                *int64  `json:"seq,omitempty"`
	ResourceType       *string `json:"resourceType,omitempty"`
	ResourceID         *int64  `json:"resourceId,omitempty"`
	ResourceLevel      *int64  `json:"resourceLevel,omitempty"`
	ResourceQuantity   *int64  `json:"resourceQuantity,omitempty"`
	// ResourceName is the rewarded item's localized name for gacha tickets,
	// materials, skill practice tickets, boost items, titles (honors and
	// Kizuna titles), MySekai materials and tools, stamps, and virtual live
	// archive items.
	ResourceName *string `json:"resourceName,omitempty"`
	// ResourceAssetbundleName is the asset bundle name the rewarded item's
	// icon path depends on; only gacha tickets, MySekai materials and tools,
	// stamps, and virtual live archive items carry one.
	ResourceAssetbundleName *string `json:"resourceAssetbundleName,omitempty"`
	// ResourceRarity is a rewarded title's rarity (low, middle, high, highest);
	// it picks the title reward icon.
	ResourceRarity *string `json:"resourceRarity,omitempty"`
}

type MissionParameterGroupLevelResponse struct {
	Seq         int64                                     `json:"seq"`
	Requirement int64                                     `json:"requirement"`
	Exp         *int64                                    `json:"exp,omitempty"`
	Quantity    *int64                                    `json:"quantity,omitempty"`
	Reward      *MissionParameterGroupLevelRewardResponse `json:"reward,omitempty"`
}

type MissionParameterGroupLevelRewardResponse struct {
	ResourceQuantity *int64 `json:"resourceQuantity,omitempty"`
	ResourceType     string `json:"resourceType"`
}

type MissionParameterGroupResponse struct {
	ID            int64                                `json:"id"`
	TotalLevels   int                                  `json:"totalLevels"`
	PreviewLevels []MissionParameterGroupLevelResponse `json:"previewLevels"`
	LastLevel     *MissionParameterGroupLevelResponse  `json:"lastLevel,omitempty"`
}

type MissionParameterGroupLevelsResponse struct {
	Items      []MissionParameterGroupLevelResponse `json:"items"`
	Pagination PaginationResponse                   `json:"pagination"`
}

type CharacterRankResponse struct {
	ID              int64    `json:"id"`
	CharacterID     int64    `json:"characterId"`
	CharacterRank   int64    `json:"characterRank"`
	Power1BonusRate *float64 `json:"power1BonusRate,omitempty"`
	Power2BonusRate *float64 `json:"power2BonusRate,omitempty"`
	Power3BonusRate *float64 `json:"power3BonusRate,omitempty"`
	// TotalExp is the cumulative character rank EXP needed to reach this rank,
	// from the same-region `levels` record with levelType "character".
	TotalExp            *int64                       `json:"totalExp,omitempty"`
	RewardResourceBoxes []MissionResourceBoxResponse `json:"rewardResourceBoxes,omitempty"`
}

type CharacterRankListResponse struct {
	Items      []CharacterRankResponse `json:"items"`
	Pagination PaginationResponse      `json:"pagination"`
}

type MissionResponse struct {
	ID                   int64                          `json:"id"`
	Family               string                         `json:"family"`
	Seq                  *int64                         `json:"seq,omitempty"`
	Sentence             *string                        `json:"sentence,omitempty"`
	ProgressSentence     *string                        `json:"progressSentence,omitempty"`
	Requirement          *int64                         `json:"requirement,omitempty"`
	CharacterID          *int64                         `json:"characterId,omitempty"`
	ParameterGroupID     *int64                         `json:"parameterGroupId,omitempty"`
	EventID              *int64                         `json:"eventId,omitempty"`
	ResourceBoxID        *int64                         `json:"resourceBoxId,omitempty"`
	StoryMissionType     *string                        `json:"storyMissionType,omitempty"`
	NormalMissionType    *string                        `json:"normalMissionType,omitempty"`
	CharacterMissionType *string                        `json:"characterMissionType,omitempty"`
	IsAchievementMission *bool                          `json:"isAchievementMission,omitempty"`
	ParameterGroup       *MissionParameterGroupResponse `json:"parameterGroup,omitempty"`
	Rewards              *[]MissionRewardResponse       `json:"rewards,omitempty"`
}

type MissionListResponse struct {
	Items      []MissionResponse  `json:"items"`
	Pagination PaginationResponse `json:"pagination"`
}

type WorldBloomListResponse struct {
	Items      []map[string]any   `json:"items"`
	Pagination PaginationResponse `json:"pagination"`
}

type PaginationResponse struct {
	Page       int  `json:"page"`
	PageSize   int  `json:"page_size"`
	Total      int  `json:"total"`
	TotalPages int  `json:"total_pages"`
	HasNext    bool `json:"has_next"`
}

type CardSupplyResponse struct {
	ID              int    `json:"id,omitempty"`
	CardSupplyType  string `json:"cardSupplyType,omitempty"`
	AssetbundleName string `json:"assetbundleName,omitempty"`
}

type SkillEffectDetailResponse struct {
	ID                      int     `json:"id,omitempty"`
	Level                   int     `json:"level,omitempty"`
	ActivateEffectDuration  float64 `json:"activateEffectDuration,omitempty"`
	ActivateEffectValueType string  `json:"activateEffectValueType,omitempty"`
	ActivateEffectValue     int     `json:"activateEffectValue,omitempty"`
	ActivateEffectValue2    int     `json:"activateEffectValue2,omitempty"`
}

type SkillEnhanceConditionResponse struct {
	ID   int    `json:"id,omitempty"`
	Seq  int    `json:"seq,omitempty"`
	Unit string `json:"unit,omitempty"`
}

type SkillEnhanceResponse struct {
	ID                      int                            `json:"id,omitempty"`
	SkillEnhanceType        string                         `json:"skillEnhanceType,omitempty"`
	ActivateEffectValueType string                         `json:"activateEffectValueType,omitempty"`
	ActivateEffectValue     int                            `json:"activateEffectValue,omitempty"`
	SkillEnhanceCondition   *SkillEnhanceConditionResponse `json:"skillEnhanceCondition,omitempty"`
}

type SkillEffectResponse struct {
	ID                        int                         `json:"id,omitempty"`
	SkillEffectType           string                      `json:"skillEffectType,omitempty"`
	ActivateNotesJudgmentType string                      `json:"activateNotesJudgmentType,omitempty"`
	ActivateLife              int                         `json:"activateLife,omitempty"`
	ActivateUnitCount         int                         `json:"activateUnitCount,omitempty"`
	ActivateCharacterRank     int                         `json:"activateCharacterRank,omitempty"`
	ConditionType             string                      `json:"conditionType,omitempty"`
	SkillEnhance              *SkillEnhanceResponse       `json:"skillEnhance,omitempty"`
	SkillEffectDetails        []SkillEffectDetailResponse `json:"skillEffectDetails,omitempty"`
}

type SkillResponse struct {
	ID                    int                   `json:"id,omitempty"`
	ShortDescription      string                `json:"shortDescription,omitempty"`
	Description           string                `json:"description,omitempty"`
	DescriptionSpriteName string                `json:"descriptionSpriteName,omitempty"`
	SkillFilterID         int                   `json:"skillFilterId,omitempty"`
	SkillEffects          []SkillEffectResponse `json:"skillEffects,omitempty"`
}

type CharacterResponse struct {
	ID               int     `json:"id,omitempty"`
	Seq              int     `json:"seq,omitempty"`
	ResourceID       int     `json:"resourceId,omitempty"`
	FirstName        string  `json:"firstName,omitempty"`
	GivenName        string  `json:"givenName,omitempty"`
	FirstNameRuby    string  `json:"firstNameRuby,omitempty"`
	GivenNameRuby    string  `json:"givenNameRuby,omitempty"`
	FirstNameEnglish string  `json:"firstNameEnglish,omitempty"`
	GivenNameEnglish string  `json:"givenNameEnglish,omitempty"`
	Gender           string  `json:"gender,omitempty"`
	Height           float64 `json:"height,omitempty"`
	Unit             string  `json:"unit,omitempty"`
	SupportUnitType  string  `json:"supportUnitType,omitempty"`
}

type CardRarityResponse struct {
	CardRarityType   string `json:"cardRarityType,omitempty"`
	Seq              int    `json:"seq,omitempty"`
	MaxLevel         int    `json:"maxLevel,omitempty"`
	TrainingMaxLevel int    `json:"trainingMaxLevel,omitempty"`
	MaxSkillLevel    int    `json:"maxSkillLevel,omitempty"`
}

type CardParameterResponse struct {
	ID                int    `json:"id,omitempty"`
	CardID            int    `json:"cardId,omitempty"`
	CardLevel         int    `json:"cardLevel,omitempty"`
	CardParameterType string `json:"cardParameterType,omitempty"`
	Power             int    `json:"power,omitempty"`
}

type CardObjectResponse struct {
	ID                           any                `json:"id,omitempty"`
	Seq                          any                `json:"seq,omitempty"`
	Attr                         any                `json:"attr,omitempty"`
	SupportUnit                  any                `json:"supportUnit,omitempty"`
	CardSkillName                any                `json:"cardSkillName,omitempty"`
	Prefix                       any                `json:"prefix,omitempty"`
	AssetbundleName              any                `json:"assetbundleName,omitempty"`
	GachaPhrase                  any                `json:"gachaPhrase,omitempty"`
	FlavorText                   any                `json:"flavorText,omitempty"`
	ReleaseAt                    any                `json:"releaseAt,omitempty"`
	ArchivePublishedAt           any                `json:"archivePublishedAt,omitempty"`
	InitialSpecialTrainingStatus any                `json:"initialSpecialTrainingStatus,omitempty"`
	CardSupply                   CardSupplyResponse `json:"cardSupply,omitempty"`
	Skill                        SkillResponse      `json:"skill,omitempty"`
	Character                    CharacterResponse  `json:"character,omitempty"`
	CardRarity                   CardRarityResponse `json:"cardRarity,omitempty"`

	SpecialTrainingPower1BonusFixed any                     `json:"specialTrainingPower1BonusFixed,omitempty"`
	SpecialTrainingPower2BonusFixed any                     `json:"specialTrainingPower2BonusFixed,omitempty"`
	SpecialTrainingPower3BonusFixed any                     `json:"specialTrainingPower3BonusFixed,omitempty"`
	CardParameters                  []CardParameterResponse `json:"cardParameters,omitempty"`
}

type CardItemsResponse struct {
	Items []CardObjectResponse `json:"items"`
}

type CardBatchItemResponse struct {
	ID              any `json:"id"`
	Prefix          any `json:"prefix"`
	AssetbundleName any `json:"assetbundleName"`
	Attr            any `json:"attr"`
	RarityType      any `json:"rarityType"`
}

type CardBatchItemsResponse struct {
	Items []CardBatchItemResponse `json:"items"`
}

type CardParamsResponse struct {
	ID                              any                     `json:"id,omitempty"`
	SpecialTrainingPower1BonusFixed any                     `json:"specialTrainingPower1BonusFixed,omitempty"`
	SpecialTrainingPower2BonusFixed any                     `json:"specialTrainingPower2BonusFixed,omitempty"`
	SpecialTrainingPower3BonusFixed any                     `json:"specialTrainingPower3BonusFixed,omitempty"`
	CardParameters                  []CardParameterResponse `json:"cardParameters,omitempty"`
}

type CardEpisodeResponse struct {
	ID               any                       `json:"id,omitempty"`
	CardID           any                       `json:"cardId,omitempty"`
	EpisodeNo        any                       `json:"episodeNo,omitempty"`
	ReleaseCondition *ReleaseConditionResponse `json:"releaseCondition,omitempty"`
}

type CardEpisodesResponse struct {
	Items []CardEpisodeResponse `json:"items"`
}

type CardEventResponse struct {
	EventID           any                       `json:"eventId,omitempty"`
	CardID            any                       `json:"cardId,omitempty"`
	BonusRate         any                       `json:"bonusRate,omitempty"`
	FinalBonusRateMin any                       `json:"finalBonusRateMin,omitempty"`
	FinalBonusRateMax any                       `json:"finalBonusRateMax,omitempty"`
	ReleaseCondition  *ReleaseConditionResponse `json:"releaseCondition,omitempty"`
	Event             map[string]any            `json:"event,omitempty"`
}

type CardEventsResponse struct {
	Items []CardEventResponse `json:"items"`
}

type GachaBannerResponse struct {
	ID              any `json:"id,omitempty"`
	Name            any `json:"name,omitempty"`
	AssetbundleName any `json:"assetbundleName,omitempty"`
	StartAt         any `json:"startAt,omitempty"`
	EndAt           any `json:"endAt,omitempty"`
}

type CardGachaResponse struct {
	Gachas []GachaBannerResponse `json:"gachas"`
}

type CardDetailResponse struct {
	Card     CardObjectResponse   `json:"card"`
	Params   CardParamsResponse   `json:"params"`
	Episodes CardEpisodesResponse `json:"episodes"`
	Events   CardEventsResponse   `json:"events"`
	Gachas   CardGachaResponse    `json:"gachas"`
}

type GachaPickupResponse struct {
	CardID any `json:"cardId,omitempty"`
	Weight any `json:"weight,omitempty"`
}

type GachaCardRarityRateResponse struct {
	ID             any     `json:"id,omitempty"`
	CardRarityType string  `json:"cardRarityType,omitempty"`
	Rate           float64 `json:"rate,omitempty"`
	LotteryType    string  `json:"lotteryType,omitempty"`
}

type GachaBehaviorResponse struct {
	ID                          any    `json:"id,omitempty"`
	GachaBehaviorType           string `json:"gachaBehaviorType,omitempty"`
	GachaSpinnableType          string `json:"gachaSpinnableType,omitempty"`
	CostResourceType            any    `json:"costResourceType,omitempty"`
	CostResourceQuantity        any    `json:"costResourceQuantity,omitempty"`
	CostResourceID              any    `json:"costResourceId,omitempty"`
	CostResourceAssetbundleName string `json:"costResourceAssetbundleName,omitempty"`
	ResourceCategory            string `json:"resourceCategory,omitempty"`
	SpinCount                   int    `json:"spinCount,omitempty"`
	ExecuteLimit                int    `json:"executeLimit,omitempty"`
	Priority                    int    `json:"priority,omitempty"`
	GroupID                     int    `json:"groupId,omitempty"`
}

type GachaDetailSubResponse struct {
	ID      any `json:"id,omitempty"`
	GachaID any `json:"gachaId,omitempty"`
	CardID  any `json:"cardId,omitempty"`
	Weight  any `json:"weight,omitempty"`
	IsWish  any `json:"isWish,omitempty"`
}

type GachaInformationResponse struct {
	Summary     any `json:"summary,omitempty"`
	Description any `json:"description,omitempty"`
}

type GachaObjectResponse struct {
	ID                     any                           `json:"id,omitempty"`
	GachaType              any                           `json:"gachaType,omitempty"`
	Name                   any                           `json:"name,omitempty"`
	AssetbundleName        any                           `json:"assetbundleName,omitempty"`
	Summary                any                           `json:"summary,omitempty"`
	StartAt                any                           `json:"startAt,omitempty"`
	EndAt                  any                           `json:"endAt,omitempty"`
	CostResourceType       any                           `json:"costResourceType,omitempty"`
	CostResourceID         any                           `json:"costResourceId,omitempty"`
	CostCount              any                           `json:"costCount,omitempty"`
	GachaPickups           []GachaPickupResponse         `json:"gachaPickups,omitempty"`
	GachaCardRarityRates   []GachaCardRarityRateResponse `json:"gachaCardRarityRates,omitempty"`
	GachaBehaviors         []GachaBehaviorResponse       `json:"gachaBehaviors,omitempty"`
	GachaDetails           []GachaDetailSubResponse      `json:"gachaDetails,omitempty"`
	GachaInformation       *GachaInformationResponse     `json:"gachaInformation,omitempty"`
	GachaCeilItemID        any                           `json:"gachaCeilItemId,omitempty"`
	WishFixedSelectCount   any                           `json:"wishFixedSelectCount,omitempty"`
	WishLimitedSelectCount any                           `json:"wishLimitedSelectCount,omitempty"`
	WishSelectCount        any                           `json:"wishSelectCount,omitempty"`
	IsShowPeriod           any                           `json:"isShowPeriod,omitempty"`
}

type GachaListItemResponse struct {
	ID              any `json:"id,omitempty"`
	GachaType       any `json:"gachaType,omitempty"`
	Name            any `json:"name,omitempty"`
	AssetbundleName any `json:"assetbundleName,omitempty"`
	StartAt         any `json:"startAt,omitempty"`
	EndAt           any `json:"endAt,omitempty"`
}

type GachaListResponse struct {
	Items      []GachaListItemResponse `json:"items"`
	Pagination PaginationResponse      `json:"pagination"`
}

type GachaRateChoiceWishResponse struct {
	ID          any    `json:"id"`
	GroupID     any    `json:"groupId"`
	LotteryType string `json:"lotteryType"`
	SelectCount int    `json:"selectCount"`
	Seq         int    `json:"seq"`
}

type GachaRateChoiceWishesResponse struct {
	GachaID                    any                           `json:"gachaId"`
	RateChoiceGachaWishGroupID any                           `json:"rateChoiceGachaWishGroupId"`
	Items                      []GachaRateChoiceWishResponse `json:"items"`
}

type CardPagination struct {
	Page       int  `json:"page"`
	PageSize   int  `json:"page_size"`
	Total      int  `json:"total"`
	TotalPages int  `json:"total_pages"`
	HasNext    bool `json:"has_next"`
}

type CardListResponse struct {
	Items      []CardObjectResponse `json:"items"`
	Pagination CardPagination       `json:"pagination"`
}

type MusicArtistResponse struct {
	ID   any `json:"id,omitempty"`
	Name any `json:"name,omitempty"`
}

type LiveStageResponse struct {
	ID   any `json:"id,omitempty"`
	Name any `json:"name,omitempty"`
}

type MusicDifficultyResponse struct {
	MusicDifficulty  any                       `json:"musicDifficulty,omitempty"`
	PlayLevel        any                       `json:"playLevel,omitempty"`
	ReleaseCondition *ReleaseConditionResponse `json:"releaseCondition,omitempty"`
}

type MusicDifficultyDetailResponse struct {
	ID               any                       `json:"id,omitempty"`
	MusicID          any                       `json:"musicId,omitempty"`
	MusicDifficulty  any                       `json:"musicDifficulty,omitempty"`
	PlayLevel        any                       `json:"playLevel,omitempty"`
	TotalNoteCount   any                       `json:"totalNoteCount,omitempty"`
	ReleaseCondition *ReleaseConditionResponse `json:"releaseCondition,omitempty"`
}

type MusicDifficultiesResponse struct {
	Items []MusicDifficultyDetailResponse `json:"items"`
}

type MusicObjectResponse struct {
	ID                 any                       `json:"id,omitempty"`
	Seq                any                       `json:"seq,omitempty"`
	Title              any                       `json:"title,omitempty"`
	Pronunciation      any                       `json:"pronunciation,omitempty"`
	Lyricist           any                       `json:"lyricist,omitempty"`
	Composer           any                       `json:"composer,omitempty"`
	Arranger           any                       `json:"arranger,omitempty"`
	AssetbundleName    any                       `json:"assetbundleName,omitempty"`
	PublishedAt        any                       `json:"publishedAt,omitempty"`
	FillerSec          any                       `json:"fillerSec,omitempty"`
	DancerCount        any                       `json:"dancerCount,omitempty"`
	SelfDancerPosition any                       `json:"selfDancerPosition,omitempty"`
	CreatorArtist      *MusicArtistResponse      `json:"creatorArtist,omitempty"`
	LiveStage          *LiveStageResponse        `json:"liveStage,omitempty"`
	ReleaseCondition   *ReleaseConditionResponse `json:"releaseCondition,omitempty"`
	Categories         []string                  `json:"categories,omitempty"`
}

type MusicListItemResponse struct {
	ID                 any                       `json:"id,omitempty"`
	Seq                any                       `json:"seq,omitempty"`
	Title              any                       `json:"title,omitempty"`
	Pronunciation      any                       `json:"pronunciation,omitempty"`
	Lyricist           any                       `json:"lyricist,omitempty"`
	Composer           any                       `json:"composer,omitempty"`
	Arranger           any                       `json:"arranger,omitempty"`
	AssetbundleName    any                       `json:"assetbundleName,omitempty"`
	PublishedAt        any                       `json:"publishedAt,omitempty"`
	FillerSec          any                       `json:"fillerSec,omitempty"`
	DancerCount        any                       `json:"dancerCount,omitempty"`
	SelfDancerPosition any                       `json:"selfDancerPosition,omitempty"`
	CreatorArtist      *MusicArtistResponse      `json:"creatorArtist,omitempty"`
	LiveStage          *LiveStageResponse        `json:"liveStage,omitempty"`
	ReleaseCondition   *ReleaseConditionResponse `json:"releaseCondition,omitempty"`
	Difficulties       []MusicDifficultyResponse `json:"difficulties,omitempty"`
	Tags               []string                  `json:"tags,omitempty"`
	Categories         []string                  `json:"categories,omitempty"`
	// Distinct game character IDs singing any vocal of this music, sorted numerically.
	VocalCharacterIDs []string `json:"vocalCharacterIds" binding:"required"`
	// Successfully synced regions whose master data holds this music ID.
	AvailableRegions []string `json:"availableRegions" binding:"required"`
	// True when JP is successfully synced and holds musics but has no record
	// with this ID while another successfully synced region has it (an
	// overseas-only song); false otherwise, including an ID no region has;
	// null while JP is not successfully synced or holds no musics.
	RegionLimited *bool `json:"regionLimited" binding:"required" extensions:"x-nullable"`
}

type MusicListResponse struct {
	Items      []MusicListItemResponse `json:"items"`
	Pagination PaginationResponse      `json:"pagination"`
}

type MusicVocalResponse struct {
	ID               any                           `json:"id,omitempty"`
	MusicID          any                           `json:"musicId,omitempty"`
	MusicVocalID     any                           `json:"musicVocalId,omitempty"`
	VocalType        any                           `json:"vocalType,omitempty"`
	AssetbundleName  any                           `json:"assetbundleName,omitempty"`
	Seq              any                           `json:"seq,omitempty"`
	PublishedAt      any                           `json:"publishedAt,omitempty"`
	Characters       []MusicVocalCharacterResponse `json:"characters,omitempty"`
	OverrideCharas   []MusicVocalCharacterResponse `json:"overrideCharas,omitempty"`
	ReleaseCondition *ReleaseConditionResponse     `json:"releaseCondition,omitempty"`
}

type MusicVocalCharacterResponse struct {
	CharacterID   any     `json:"characterId,omitempty"`
	CharacterType *string `json:"characterType,omitempty" extensions:"x-nullable"`
	SortOrder     any     `json:"sortOrder,omitempty"`
	Name          *string `json:"name" binding:"required" extensions:"x-nullable"`
}

type MusicVocalsResponse struct {
	Items []MusicVocalResponse `json:"items"`
}

type MusicDetailResponse struct {
	Music          MusicObjectResponse             `json:"music,omitempty"`
	Difficulties   []MusicDifficultyDetailResponse `json:"difficulties,omitempty"`
	Vocals         []MusicVocalResponse            `json:"vocals,omitempty"`
	Tags           []string                        `json:"tags,omitempty"`
	Categories     []string                        `json:"categories,omitempty"`
	MusicVideos    []MusicVideoResponse            `json:"musicVideos"`
	MusicOriginals []MusicOriginalResponse         `json:"musicOriginals" binding:"required"`
}

type MusicVideoResponse struct {
	Category        string `json:"category" enums:"original,mv_2d"`
	AssetbundleName string `json:"assetbundleName"`
	MusicVocalID    string `json:"musicVocalId,omitempty"`
}

type MusicOriginalResponse struct {
	ID        string `json:"id" binding:"required"`
	MusicID   string `json:"musicId" binding:"required"`
	VideoLink string `json:"videoLink" binding:"required"`
}

type UnitProfileObjectResponse struct {
	ID        any `json:"id,omitempty"`
	Unit      any `json:"unit,omitempty"`
	UnitName  any `json:"unitName,omitempty"`
	ColorCode any `json:"colorCode,omitempty"`
}

type UnitProfileListResponse struct {
	Items      []UnitProfileObjectResponse `json:"items"`
	Pagination PaginationResponse          `json:"pagination"`
}

type UnitProfileMemberResponse struct {
	ID               any   `json:"id,omitempty"`
	GameCharacterID  int64 `json:"gameCharacterId,omitempty"`
	Unit             any   `json:"unit,omitempty"`
	ColorCode        any   `json:"colorCode,omitempty"`
	FirstName        any   `json:"firstName,omitempty"`
	GivenName        any   `json:"givenName,omitempty"`
	FirstNameEnglish any   `json:"firstNameEnglish,omitempty"`
	GivenNameEnglish any   `json:"givenNameEnglish,omitempty"`
	ResourceID       any   `json:"resourceId,omitempty"`
}

type UnitProfileMembersResponse struct {
	Items []UnitProfileMemberResponse `json:"items"`
}

type GameCharacterUnitObjectResponse struct {
	ID              any `json:"id,omitempty"`
	GameCharacterID any `json:"gameCharacterId,omitempty"`
	Unit            any `json:"unit,omitempty"`
	ColorCode       any `json:"colorCode,omitempty"`
}

type GameCharacterUnitListResponse struct {
	Items      []GameCharacterUnitObjectResponse `json:"items"`
	Pagination PaginationResponse                `json:"pagination"`
}

type GameCharacterObjectResponse struct {
	ID               int     `json:"id,omitempty"`
	Seq              int     `json:"seq,omitempty"`
	ResourceID       int     `json:"resourceId,omitempty"`
	FirstName        *string `json:"firstName,omitempty" extensions:"x-nullable"`
	GivenName        *string `json:"givenName,omitempty" extensions:"x-nullable"`
	FirstNameRuby    *string `json:"firstNameRuby,omitempty" extensions:"x-nullable"`
	GivenNameRuby    *string `json:"givenNameRuby,omitempty" extensions:"x-nullable"`
	FirstNameEnglish *string `json:"firstNameEnglish,omitempty" extensions:"x-nullable"`
	GivenNameEnglish *string `json:"givenNameEnglish,omitempty" extensions:"x-nullable"`
	Gender           *string `json:"gender,omitempty" extensions:"x-nullable"`
	Unit             *string `json:"unit,omitempty" extensions:"x-nullable"`
	Height           float64 `json:"height,omitempty"`
	SupportUnitType  *string `json:"supportUnitType,omitempty" extensions:"x-nullable"`
}

type GameCharacterListResponse struct {
	Items      []GameCharacterObjectResponse `json:"items"`
	Pagination PaginationResponse            `json:"pagination"`
}

type GameCharacterProfileResponse struct {
	Birthday       string `json:"birthday,omitempty"`
	CharacterVoice string `json:"characterVoice,omitempty"`
	FavoriteFood   string `json:"favoriteFood,omitempty"`
	HatedFood      string `json:"hatedFood,omitempty"`
	Height         string `json:"height,omitempty"`
	Hobby          string `json:"hobby,omitempty"`
	Introduction   string `json:"introduction,omitempty"`
	School         string `json:"school,omitempty"`
	SchoolYear     string `json:"schoolYear,omitempty"`
	SpecialSkill   string `json:"specialSkill,omitempty"`
	Weak           string `json:"weak,omitempty"`
}

type EventUnitResponse struct {
	Unit      any `json:"unit,omitempty"`
	UnitName  any `json:"unitName,omitempty"`
	ColorCode any `json:"colorCode,omitempty"`
}

type EventVirtualLiveResponse struct {
	AssetbundleName any `json:"assetbundleName,omitempty"`
	EndAt           any `json:"endAt,omitempty"`
	ID              any `json:"id,omitempty"`
	Name            any `json:"name,omitempty"`
	StartAt         any `json:"startAt,omitempty"`
	VirtualLiveType any `json:"virtualLiveType,omitempty"`
}

type EventBannerGameCharacterResponse struct {
	GameCharacterUnitID any `json:"gameCharacterUnitId,omitempty"`
	GameCharacterID     any `json:"gameCharacterId,omitempty"`
	Unit                any `json:"unit,omitempty"`
	ColorCode           any `json:"colorCode,omitempty"`
	FirstName           any `json:"firstName,omitempty"`
	GivenName           any `json:"givenName,omitempty"`
}

type EventObjectResponse struct {
	ID                  any                               `json:"id,omitempty"`
	EventType           any                               `json:"eventType,omitempty"`
	Name                any                               `json:"name,omitempty"`
	AssetbundleName     any                               `json:"assetbundleName,omitempty"`
	BgmAssetbundleName  any                               `json:"bgmAssetbundleName,omitempty"`
	Unit                *EventUnitResponse                `json:"unit,omitempty"`
	BannerGameCharacter *EventBannerGameCharacterResponse `json:"bannerGameCharacter,omitempty"`
	StartAt             any                               `json:"startAt,omitempty"`
	AggregateAt         any                               `json:"aggregateAt,omitempty"`
	ClosedAt            any                               `json:"closedAt,omitempty"`
	EventBreakTimeID    any                               `json:"eventBreakTimeId,omitempty"`
	EventPointIcon      any                               `json:"eventPointIcon,omitempty"`
	VirtualLive         *EventVirtualLiveResponse         `json:"virtualLive,omitempty"`
}

type CurrentEventResponse struct {
	ID              any `json:"id,omitempty"`
	Name            any `json:"name,omitempty"`
	StartAt         any `json:"startAt,omitempty"`
	AggregateAt     any `json:"aggregateAt,omitempty"`
	AssetbundleName any `json:"assetbundleName,omitempty"`
	ClosedAt        any `json:"closedAt,omitempty"`
	EventType       any `json:"eventType,omitempty"`
	Unit            any `json:"unit,omitempty"`
}

type EventListItemResponse struct {
	ID                         any `json:"id,omitempty"`
	EventType                  any `json:"eventType,omitempty"`
	Name                       any `json:"name,omitempty"`
	AssetbundleName            any `json:"assetbundleName,omitempty"`
	Unit                       any `json:"unit,omitempty"`
	BannerGameCharacterID      any `json:"bannerGameCharacterId,omitempty"`
	StartAt                    any `json:"startAt,omitempty"`
	AggregateAt                any `json:"aggregateAt,omitempty"`
	ClosedAt                   any `json:"closedAt,omitempty"`
	IsCountLeaderCharacterPlay any `json:"isCountLeaderCharacterPlay,omitempty"`
}

type EventListResponse struct {
	Items      []EventListItemResponse `json:"items"`
	Pagination PaginationResponse      `json:"pagination"`
}

// SearchResponse is the cross-language search answer: one page of each
// requested kind, with the items of that kind's list. Without `type` every
// kind is present; with it, only that kind.
type SearchResponse struct {
	Musics *MusicListResponse `json:"musics,omitempty"`
	Cards  *CardListResponse  `json:"cards,omitempty"`
	Events *EventListResponse `json:"events,omitempty"`
}

type GameNewsItemResponse struct {
	ID                    any    `json:"id,omitempty"`
	Seq                   any    `json:"seq,omitempty"`
	DisplayOrder          any    `json:"displayOrder,omitempty"`
	InformationType       any    `json:"informationType,omitempty"`
	InformationTag        any    `json:"informationTag,omitempty"`
	BrowseType            any    `json:"browseType,omitempty"`
	Platform              any    `json:"platform,omitempty"`
	Title                 any    `json:"title,omitempty"`
	Path                  any    `json:"path,omitempty"`
	StartAt               int64  `json:"startAt" binding:"required"`
	BannerAssetbundleName any    `json:"bannerAssetbundleName,omitempty"`
	EndAt                 *int64 `json:"endAt,omitempty" extensions:"x-nullable"`
}

type GameNewsListResponse struct {
	Items []GameNewsItemResponse `json:"items"`
}

type ReleaseConditionResponse struct {
	ID                   int    `json:"id,omitempty"`
	ReleaseConditionType string `json:"releaseConditionType,omitempty"`
	Sentence             string `json:"sentence,omitempty"`
}

type EventCardBonusLimitResponse struct {
	EventID          int                       `json:"eventId,omitempty"`
	MemberCountLimit int                       `json:"memberCountLimit,omitempty"`
	ReleaseCondition *ReleaseConditionResponse `json:"releaseCondition,omitempty"`
}

type EventDeckBonusResponse struct {
	EventID             int                       `json:"eventId,omitempty"`
	GameCharacterUnitID int                       `json:"gameCharacterUnitId,omitempty"`
	GameCharacterID     int                       `json:"gameCharacterId,omitempty"`
	Unit                string                    `json:"unit,omitempty"`
	FirstName           string                    `json:"firstName,omitempty"`
	GivenName           string                    `json:"givenName,omitempty"`
	ColorCode           string                    `json:"colorCode,omitempty"`
	CardAttr            string                    `json:"cardAttr,omitempty"`
	BonusRate           int                       `json:"bonusRate,omitempty"`
	ReleaseCondition    *ReleaseConditionResponse `json:"releaseCondition,omitempty"`
}

type EventHonorBonusResponse struct {
	EventID          int                       `json:"eventId,omitempty"`
	HonorID          int                       `json:"honorId,omitempty"`
	BonusRate        int                       `json:"bonusRate,omitempty"`
	ReleaseCondition *ReleaseConditionResponse `json:"releaseCondition,omitempty"`
}

type EventMysekaiFixtureGameCharacterPerformanceBonusLimitResponse struct {
	EventID          int                       `json:"eventId,omitempty"`
	BonusRateLimit   int                       `json:"bonusRateLimit,omitempty"`
	ReleaseCondition *ReleaseConditionResponse `json:"releaseCondition,omitempty"`
}

type EventRarityBonusRateResponse struct {
	CardRarityType string `json:"cardRarityType,omitempty"`
	MasterRank     int    `json:"masterRank,omitempty"`
	BonusRate      int    `json:"bonusRate,omitempty"`
}

type EventRewardRangeResponse struct {
	ID                  int                          `json:"id,omitempty"`
	EventID             int                          `json:"eventId,omitempty"`
	FromRank            int                          `json:"fromRank,omitempty"`
	ToRank              int                          `json:"toRank,omitempty"`
	IsToRankBorder      bool                         `json:"isToRankBorder,omitempty"`
	EventRankingRewards []EventRankingRewardResponse `json:"eventRankingRewards,omitempty"`
}

type EventRankingRewardResponse struct {
	ID                        int                             `json:"id,omitempty"`
	EventRankingRewardRangeID int                             `json:"eventRankingRewardRangeId,omitempty"`
	Seq                       int                             `json:"seq,omitempty"`
	ResourceBoxID             int                             `json:"resourceBoxId,omitempty"`
	RewardConditionType       string                          `json:"rewardConditionType,omitempty"`
	ConditionValue            int                             `json:"conditionValue,omitempty"`
	ResourceBox               *EventRewardResourceBoxResponse `json:"resourceBox,omitempty"`
}

type EventRewardResourceBoxResponse struct {
	ID                 int                            `json:"id,omitempty"`
	ResourceBoxPurpose string                         `json:"resourceBoxPurpose,omitempty"`
	ResourceBoxType    string                         `json:"resourceBoxType,omitempty"`
	Details            []EventRewardResourceBoxDetail `json:"details,omitempty"`
}

type EventRewardResourceBoxDetail struct {
	ResourceBoxPurpose string                    `json:"resourceBoxPurpose,omitempty"`
	ResourceBoxID      int                       `json:"resourceBoxId,omitempty"`
	Seq                int                       `json:"seq,omitempty"`
	ResourceType       string                    `json:"resourceType,omitempty"`
	ResourceID         int                       `json:"resourceId,omitempty"`
	ResourceLevel      int                       `json:"resourceLevel,omitempty"`
	ResourceQuantity   int                       `json:"resourceQuantity,omitempty"`
	Honor              *EventRewardHonorResponse `json:"honor,omitempty"`
	// ResourceName is the rewarded item's localized name for gacha tickets,
	// materials, skill practice tickets, boost items, titles (honors and
	// Kizuna titles), MySekai materials and tools, stamps, and virtual live
	// archive items.
	ResourceName string `json:"resourceName,omitempty"`
	// ResourceAssetbundleName is the asset bundle name the rewarded item's
	// icon path depends on; only gacha tickets, MySekai materials and tools,
	// stamps, and virtual live archive items carry one.
	ResourceAssetbundleName string `json:"resourceAssetbundleName,omitempty"`
	// ResourceRarity is a rewarded title's rarity (low, middle, high, highest);
	// it picks the title reward icon.
	ResourceRarity string `json:"resourceRarity,omitempty"`
}

type EventRewardHonorResponse struct {
	ID               int                     `json:"id,omitempty"`
	GroupID          int                     `json:"groupId,omitempty"`
	HonorRarity      string                  `json:"honorRarity,omitempty"`
	HonorMissionType string                  `json:"honorMissionType,omitempty"`
	HonorType        string                  `json:"honorType,omitempty"`
	AssetbundleName  string                  `json:"assetbundleName,omitempty"`
	Name             string                  `json:"name,omitempty"`
	Levels           []EventRewardHonorLevel `json:"levels,omitempty"`
	Group            *EventRewardHonorGroup  `json:"group,omitempty"`
}

type EventRewardHonorLevel struct {
	HonorID         int    `json:"honorId,omitempty"`
	Level           int    `json:"level,omitempty"`
	Bonus           int    `json:"bonus,omitempty"`
	Description     string `json:"description,omitempty"`
	HonorRarity     string `json:"honorRarity,omitempty"`
	AssetbundleName string `json:"assetbundleName,omitempty"`
}

type EventRewardHonorGroup struct {
	ID                        int    `json:"id,omitempty"`
	Name                      string `json:"name,omitempty"`
	HonorType                 string `json:"honorType,omitempty"`
	BackgroundAssetbundleName string `json:"backgroundAssetbundleName,omitempty"`
	FrameName                 string `json:"frameName,omitempty"`
}

type EventRewardsResponse struct {
	Items []EventRewardRangeResponse `json:"items"`
}

type EventDetailRewardsSummaryResponse struct {
	TotalRangeCount   int    `json:"totalRangeCount"`
	TotalRewardCount  int    `json:"totalRewardCount"`
	PreviewRangeCount int    `json:"previewRangeCount"`
	HasMore           bool   `json:"hasMore"`
	FullEndpoint      string `json:"fullEndpoint"`
}

type EventDetailRewardsPreviewResponse struct {
	Summary       EventDetailRewardsSummaryResponse `json:"summary"`
	PreviewRanges []EventRewardRangeResponse        `json:"previewRanges"`
}

type EventDetailCardsSectionResponse struct {
	Items []EventCardResponse `json:"items"`
	Count int                 `json:"count"`
}

type EventDetailMusicsSectionResponse struct {
	Items []EventMusicResponse `json:"items"`
	Count int                  `json:"count"`
}

type EventDetailAggregateResponse struct {
	Event            EventObjectResponse               `json:"event"`
	AvailableRegions []string                          `json:"availableRegions"`
	IsCurrentEvent   bool                              `json:"isCurrentEvent"`
	Bonuses          EventBonusesResponse              `json:"bonuses"`
	Cards            EventDetailCardsSectionResponse   `json:"cards"`
	Musics           EventDetailMusicsSectionResponse  `json:"musics"`
	Rewards          EventDetailRewardsPreviewResponse `json:"rewards"`
}

type EventMusicResponse struct {
	EventID          int                       `json:"eventId,omitempty"`
	MusicID          int                       `json:"musicId,omitempty"`
	Seq              int                       `json:"seq,omitempty"`
	Title            string                    `json:"title,omitempty"`
	Name             string                    `json:"name,omitempty"`
	AssetbundleName  string                    `json:"assetbundleName,omitempty"`
	ReleaseCondition *ReleaseConditionResponse `json:"releaseCondition,omitempty"`
	// Successfully synced regions whose master data holds this music ID, as
	// availableRegions on music list items.
	AvailableRegions []string `json:"availableRegions" binding:"required"`
}

type EventMusicsResponse struct {
	Items []EventMusicResponse `json:"items"`
}

type EventCardResponse struct {
	EventID                      int                       `json:"eventId,omitempty"`
	CardID                       int                       `json:"cardId,omitempty"`
	BonusRate                    int                       `json:"bonusRate,omitempty"`
	LeaderBonusRate              int                       `json:"leaderBonusRate,omitempty"`
	Title                        string                    `json:"title,omitempty"`
	Name                         string                    `json:"name,omitempty"`
	Prefix                       string                    `json:"prefix,omitempty"`
	AssetbundleName              string                    `json:"assetbundleName,omitempty"`
	Attr                         string                    `json:"attr,omitempty"`
	CardRarityType               string                    `json:"cardRarityType,omitempty"`
	InitialSpecialTrainingStatus string                    `json:"initialSpecialTrainingStatus,omitempty"`
	ReleaseCondition             *ReleaseConditionResponse `json:"releaseCondition,omitempty"`
}

type EventCardsResponse struct {
	Items []EventCardResponse `json:"items"`
}

type EventBonusesResponse struct {
	EventCardBonusLimits                                   []EventCardBonusLimitResponse                                   `json:"eventCardBonusLimits"`
	EventDeckBonuses                                       []EventDeckBonusResponse                                        `json:"eventDeckBonuses"`
	EventHonorBonuses                                      []EventHonorBonusResponse                                       `json:"eventHonorBonuses"`
	EventMysekaiFixtureGameCharacterPerformanceBonusLimits []EventMysekaiFixtureGameCharacterPerformanceBonusLimitResponse `json:"eventMysekaiFixtureGameCharacterPerformanceBonusLimits"`
	EventRarityBonusRates                                  []EventRarityBonusRateResponse                                  `json:"eventRarityBonusRates"`
}

type VirtualLiveObjectResponse struct {
	ID                                   int                           `json:"id" binding:"required"`
	Name                                 string                        `json:"name" binding:"required"`
	AssetbundleName                      string                        `json:"assetbundleName" binding:"required"`
	Seq                                  int                           `json:"seq" binding:"required"`
	VirtualLiveType                      string                        `json:"virtualLiveType" binding:"required"`
	VirtualLivePlatform                  string                        `json:"virtualLivePlatform" binding:"required"`
	StartAt                              int64                         `json:"startAt" binding:"required"`
	EndAt                                int64                         `json:"endAt" binding:"required"`
	RankingAnnounceAt                    int64                         `json:"rankingAnnounceAt" binding:"required"`
	ArchiveReleaseConditionID            int                           `json:"archiveReleaseConditionId,omitempty"`
	SubGameCharacterPenlightColorGroupID int                           `json:"subGameCharacterPenlightColorGroupId,omitempty"`
	VirtualLiveAppeals                   []VirtualLiveAppeal           `json:"virtualLiveAppeals,omitempty"`
	VirtualLiveBeginnerSchedules         []VirtualLiveBeginnerSchedule `json:"virtualLiveBeginnerSchedules,omitempty"`
	VirtualLiveBackgroundMusics          []VirtualLiveBackgroundMusic  `json:"virtualLiveBackgroundMusics,omitempty"`
	VirtualLiveCheerPointRewards         []map[string]any              `json:"virtualLiveCheerPointRewards,omitempty"`
	VirtualLiveInformation               VirtualLiveInformation        `json:"virtualLiveInformation,omitempty"`
	VirtualLiveWaitingRoom               VirtualLiveWaitingRoom        `json:"virtualLiveWaitingRoom,omitempty"`
	VirtualLiveCharacters                []VirtualLiveCharacter        `json:"virtualLiveCharacters,omitempty"`
	VirtualLiveRewards                   []VirtualLiveReward           `json:"virtualLiveRewards,omitempty"`
	VirtualLiveReward                    *VirtualLiveReward            `json:"virtualLiveReward,omitempty"`
	// VirtualLiveTotalCheerPointRewards are a solo virtual live's rewards for
	// the Virtual Cheer Coins spent in total, by threshold. Other lives have
	// none.
	VirtualLiveTotalCheerPointRewards []VirtualLiveTotalCheerPointReward `json:"virtualLiveTotalCheerPointRewards,omitempty"`
	// VirtualLiveTotalCheerPointSurplusReward is a solo virtual live's reward
	// for every BasePoint coins spent that no threshold reward counts.
	VirtualLiveTotalCheerPointSurplusReward *VirtualLiveTotalCheerPointSurplusReward `json:"virtualLiveTotalCheerPointSurplusReward,omitempty" extensions:"x-nullable"`
	// VirtualLiveVirtualItemOverrideCost is the item a solo virtual live's
	// cheer items cost in place of virtual coins and crystals.
	VirtualLiveVirtualItemOverrideCost *VirtualLiveVirtualItemOverrideCost `json:"virtualLiveVirtualItemOverrideCost,omitempty" extensions:"x-nullable"`
	VirtualLiveGroup                   map[string]any                      `json:"virtualLiveGroup,omitempty" extensions:"x-nullable"`
	ScreenMvMusicVocal                 map[string]any                      `json:"screenMvMusicVocal,omitempty" extensions:"x-nullable"`
	Pamphlet                           map[string]any                      `json:"pamphlet" binding:"required" extensions:"x-nullable"`
	Ticket                             map[string]any                      `json:"ticket" binding:"required" extensions:"x-nullable"`
}

type VirtualLiveListResponse struct {
	Items      []VirtualLiveListItemResponse `json:"items" binding:"required"`
	Pagination PaginationResponse            `json:"pagination" binding:"required"`
}

type VirtualLiveListItemResponse struct {
	ID              int    `json:"id" binding:"required"`
	Name            string `json:"name" binding:"required"`
	VirtualLiveType string `json:"virtualLiveType" binding:"required"`
	AssetbundleName string `json:"assetbundleName" binding:"required"`
	StartAt         int64  `json:"startAt" binding:"required"`
	EndAt           int64  `json:"endAt" binding:"required"`
	// VirtualLiveGroup is the group a grouped live (a virtual message or solo
	// live) belongs to. Such lives have no banner of their own; the group's
	// assetbundleName names it.
	VirtualLiveGroup *VirtualLiveGroupSummaryResponse `json:"virtualLiveGroup,omitempty"`
}

type VirtualLiveGroupSummaryResponse struct {
	ID                   int    `json:"id" binding:"required"`
	Name                 string `json:"name" binding:"required"`
	AssetbundleName      string `json:"assetbundleName,omitempty"`
	VirtualLiveGroupType string `json:"virtualLiveGroupType,omitempty"`
}

type VirtualLiveInformation struct {
	Summary       string `json:"summary,omitempty"`
	Description   string `json:"description,omitempty"`
	VirtualLiveID int    `json:"virtualLiveId,omitempty"`
}

type VirtualLiveWaitingRoom struct {
	ID                   int    `json:"id" binding:"required"`
	AssetbundleName      string `json:"assetbundleName" binding:"required"`
	LobbyAssetbundleName string `json:"lobbyAssetbundleName,omitempty"`
	StartAt              int64  `json:"startAt" binding:"required"`
	EndAt                int64  `json:"endAt" binding:"required"`
	VirtualLiveID        int    `json:"virtualLiveId" binding:"required"`
}

type VirtualLiveCharacter struct {
	ID                         int    `json:"id" binding:"required"`
	Seq                        int    `json:"seq" binding:"required"`
	GameCharacterUnitID        int    `json:"gameCharacterUnitId,omitempty"`
	SubGameCharacter2dID       int    `json:"subGameCharacter2dId,omitempty"`
	VirtualLivePerformanceType string `json:"virtualLivePerformanceType,omitempty"`
	VirtualLiveID              int    `json:"virtualLiveId" binding:"required"`
}

type VirtualLiveReward struct {
	ID              int                           `json:"id" binding:"required"`
	ResourceBoxID   int                           `json:"resourceBoxId" binding:"required"`
	VirtualLiveID   int                           `json:"virtualLiveId" binding:"required"`
	VirtualLiveType string                        `json:"virtualLiveType" binding:"required"`
	ResourceBox     *VirtualLiveRewardResourceBox `json:"resourceBox,omitempty"`
}

type VirtualLiveTotalCheerPointReward struct {
	ID            int                           `json:"id" binding:"required"`
	VirtualLiveID int                           `json:"virtualLiveId" binding:"required"`
	Threshold     int64                         `json:"threshold" binding:"required"`
	ResourceBoxID int                           `json:"resourceBoxId" binding:"required"`
	ResourceBox   *VirtualLiveRewardResourceBox `json:"resourceBox,omitempty"`
}

type VirtualLiveTotalCheerPointSurplusReward struct {
	ID            int                           `json:"id" binding:"required"`
	VirtualLiveID int                           `json:"virtualLiveId" binding:"required"`
	BasePoint     int64                         `json:"basePoint" binding:"required"`
	ResourceBoxID int                           `json:"resourceBoxId" binding:"required"`
	ResourceBox   *VirtualLiveRewardResourceBox `json:"resourceBox,omitempty"`
}

type VirtualLiveVirtualItemOverrideCost struct {
	ID               int    `json:"id" binding:"required"`
	VirtualLiveID    int    `json:"virtualLiveId" binding:"required"`
	CostResourceType string `json:"costResourceType" binding:"required"`
	CostResourceID   int    `json:"costResourceId" binding:"required"`
	AssetbundleName  string `json:"assetbundleName,omitempty"`
	// CostResourceName is the cost item's localized name, for the item types
	// reward details name.
	CostResourceName string `json:"costResourceName,omitempty"`
	// CostResourceAssetbundleName is the asset bundle name the cost item's
	// icon path depends on, when it has one.
	CostResourceAssetbundleName string `json:"costResourceAssetbundleName,omitempty"`
}

type VirtualLiveRewardResourceBox struct {
	ID                 int                                  `json:"id,omitempty"`
	ResourceBoxPurpose string                               `json:"resourceBoxPurpose,omitempty"`
	ResourceBoxType    string                               `json:"resourceBoxType,omitempty"`
	Details            []VirtualLiveRewardResourceBoxDetail `json:"details,omitempty"`
}

type VirtualLiveRewardResourceBoxDetail struct {
	ResourceType     string                    `json:"resourceType,omitempty"`
	ResourceID       int                       `json:"resourceId,omitempty"`
	ResourceLevel    int                       `json:"resourceLevel,omitempty"`
	ResourceQuantity int                       `json:"resourceQuantity,omitempty"`
	Seq              int                       `json:"seq,omitempty"`
	Honor            *EventRewardHonorResponse `json:"honor,omitempty"`
	// ResourceName is the rewarded item's localized name for gacha tickets,
	// materials, skill practice tickets, boost items, titles (honors and
	// Kizuna titles), MySekai materials and tools, stamps, and virtual live
	// archive items.
	ResourceName string `json:"resourceName,omitempty"`
	// ResourceAssetbundleName is the asset bundle name the rewarded item's
	// icon path depends on; only gacha tickets, MySekai materials and tools,
	// stamps, and virtual live archive items carry one.
	ResourceAssetbundleName string `json:"resourceAssetbundleName,omitempty"`
	// ResourceRarity is a rewarded title's rarity (low, middle, high, highest);
	// it picks the title reward icon.
	ResourceRarity string `json:"resourceRarity,omitempty"`
}

type VirtualLiveAppeal struct {
	ID                     int    `json:"id" binding:"required"`
	AppealText             string `json:"appealText" binding:"required"`
	VirtualLiveStageStatus string `json:"virtualLiveStageStatus" binding:"required"`
	VirtualLiveID          int    `json:"virtualLiveId" binding:"required"`
}

type VirtualLiveBeginnerSchedule struct {
	ID            int    `json:"id" binding:"required"`
	DayOfWeek     string `json:"dayOfWeek" binding:"required"`
	StartTime     string `json:"startTime" binding:"required"`
	EndTime       string `json:"endTime" binding:"required"`
	VirtualLiveID int    `json:"virtualLiveId" binding:"required"`
}

type VirtualLiveBackgroundMusic struct {
	ID                int `json:"id" binding:"required"`
	BackgroundMusicID int `json:"backgroundMusicId" binding:"required"`
	VirtualLiveID     int `json:"virtualLiveId" binding:"required"`
}

type VirtualLiveItemsResponse struct {
	Items []VirtualLiveItem `json:"items" binding:"required"`
}

type VirtualLiveItem struct {
	ID                    int    `json:"id" binding:"required"`
	Name                  string `json:"name" binding:"required"`
	AssetbundleName       string `json:"assetbundleName" binding:"required"`
	EffectAssetbundleName string `json:"effectAssetbundleName" binding:"required"`
	EffectExpressionType  string `json:"effectExpressionType" binding:"required"`
	VirtualItemCategory   string `json:"virtualItemCategory" binding:"required"`
	VirtualItemLabelType  string `json:"virtualItemLabelType,omitempty"`
	Priority              int    `json:"priority" binding:"required"`
	Seq                   int    `json:"seq" binding:"required"`
	CostJewel             int    `json:"costJewel" binding:"required"`
	CostVirtualCoin       int    `json:"costVirtualCoin" binding:"required"`
	Unit                  string `json:"unit,omitempty"`
	GameCharacterUnitID   int    `json:"gameCharacterUnitId,omitempty"`
	SubGameCharacterID    int    `json:"subGameCharacterId,omitempty"`
	CheerPoint            int    `json:"cheerPoint,omitempty"`
}

type VirtualLiveSchedulesResponse struct {
	Items []VirtualLiveSchedule `json:"items" binding:"required"`
}

type VirtualLiveSchedule struct {
	ID            int   `json:"id" binding:"required"`
	Seq           int   `json:"seq" binding:"required"`
	StartAt       int64 `json:"startAt" binding:"required"`
	EndAt         int64 `json:"endAt" binding:"required"`
	IsAfterEvent  bool  `json:"isAfterEvent,omitempty"`
	NoticeGroupID int   `json:"noticeGroupId,omitempty"`
	VirtualLiveID int   `json:"virtualLiveId" binding:"required"`
}

type VirtualLiveSetlistsResponse struct {
	Items []VirtualLiveSetlist `json:"items" binding:"required"`
}

type VirtualLiveSetlist struct {
	ID                     int    `json:"id" binding:"required"`
	Seq                    int    `json:"seq" binding:"required"`
	AssetbundleName        string `json:"assetbundleName,omitempty"`
	VirtualLiveSetlistType string `json:"virtualLiveSetlistType" binding:"required"`
	VirtualLiveStageID     int    `json:"virtualLiveStageId,omitempty"`
	MusicID                int    `json:"musicId,omitempty"`
	MusicVocalID           int    `json:"musicVocalId,omitempty"`
	VirtualLiveID          int    `json:"virtualLiveId" binding:"required"`
	Character3dID1         int    `json:"character3dId1,omitempty"`
	Character3dID2         int    `json:"character3dId2,omitempty"`
	Character3dID3         int    `json:"character3dId3,omitempty"`
	Character3dID4         int    `json:"character3dId4,omitempty"`
	Character3dID5         int    `json:"character3dId5,omitempty"`
	Character3dID6         int    `json:"character3dId6,omitempty"`
}

type Character3DBatchItem struct {
	ID              int64  `json:"id" binding:"required"`
	GameCharacterID int64  `json:"gameCharacterId" binding:"required"`
	Unit            string `json:"unit,omitempty"`
	Name            string `json:"name,omitempty"`
}

type Character3DBatchResponse struct {
	Items      []Character3DBatchItem `json:"items" binding:"required"`
	MissingIDs []int64                `json:"missingIds" binding:"required"`
}

type Character2DBatchItem struct {
	ID                   int64  `json:"id" binding:"required"`
	GameCharacterID      int64  `json:"gameCharacterId" binding:"required"`
	CharacterType        string `json:"characterType"`
	Unit                 string `json:"unit"`
	AssetName            string `json:"assetName,omitempty"`
	IsNextGrade          *bool  `json:"isNextGrade,omitempty"`
	IsEnabledFlipDisplay *bool  `json:"isEnabledFlipDisplay,omitempty"`
	DisplayName          string `json:"displayName,omitempty"`
}

type Character2DBatchResponse struct {
	Items      []Character2DBatchItem `json:"items" binding:"required"`
	MissingIDs []int64                `json:"missingIds" binding:"required"`
}

type MasterDataStatusListResponse struct {
	Items []masterdata.SyncStatus `json:"items"`
}

type MasterDataSyncResponse struct {
	Status       string                  `json:"status"`
	Items        []masterdata.SyncStatus `json:"items"`
	Regions      []string                `json:"regions"`
	SyncRunning  bool                    `json:"sync_running"`
	StartupReady bool                    `json:"startup_ready"`
}

type MasterDataAdminStatusResponse struct {
	Status       string                  `json:"status"`
	Items        []masterdata.SyncStatus `json:"items"`
	Regions      []string                `json:"regions"`
	SyncRunning  bool                    `json:"sync_running"`
	StartupReady bool                    `json:"startup_ready"`
}

// MasterDataLease reports the cross-pod sync lease diagnostics surfaced on
// the admin surface (see docs/distributed-sync-coordination.md).
type MasterDataLease struct {
	Held      bool      `json:"held"`
	Holder    string    `json:"holder"`
	Token     int64     `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

type MasterDataLeaseResponse struct {
	Status string           `json:"status"`
	Lease  *MasterDataLease `json:"lease"` // null when sync lease coordination is disabled
}

// EdgeCachePurgeResponse lists the Cloudflare cache tags a manual purge
// purged.
type EdgeCachePurgeResponse struct {
	Status string   `json:"status" example:"ok"`
	Tags   []string `json:"tags" example:"region-all,region-jp"`
}

type ProfileUser struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Email       string `json:"email"`
}

type ProfileAuthDebug struct {
	AdminClaim    string   `json:"admin_claim"`
	ClaimValues   []string `json:"claim_values"`
	MatchedValues []string `json:"matched_values"`
}

type ProfileResponse struct {
	User      ProfileUser       `json:"user"`
	AuthDebug *ProfileAuthDebug `json:"auth_debug,omitempty"`
}
