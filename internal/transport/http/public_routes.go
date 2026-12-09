package http

import (
	"github.com/gin-gonic/gin"

	cardhandlers "sekai-master-api/internal/transport/http/handlers/cards"
	eventhandlers "sekai-master-api/internal/transport/http/handlers/events"
	gachahandlers "sekai-master-api/internal/transport/http/handlers/gachas"
	gamenewshandlers "sekai-master-api/internal/transport/http/handlers/gamenews"
	lookuphandlers "sekai-master-api/internal/transport/http/handlers/lookups"
	musichandlers "sekai-master-api/internal/transport/http/handlers/musics"
	systemhandlers "sekai-master-api/internal/transport/http/handlers/system"
	virtuallivehandlers "sekai-master-api/internal/transport/http/handlers/virtuallives"
)

// cachedRoutes are the public routes whose responses the response cache keeps
// (docs/postgres-master-data-store.md, "Caching"): the routes measured slowest
// because they compute their answer. A route may be added only if its
// response depends on nothing but its path, query, the region's stored data,
// the build, and time reported through cachehint.ValidUntil.
//
// Known exception: the event detail also carries availableRegions (on the
// event and on each of its songs), which depend on every region's sync state.
// Those fields can lag behind another region's sync until this region's next
// sync or the cache TTL (docs/api.md).
var cachedRoutes = []string{
	"/api/v1/costume3ds/:region/list",
	"/api/v1/costume3dOutfits/:region/list",
	"/api/v1/costume3dOutfits/:region/:id",
	"/api/v1/events/:region/list",
	"/api/v1/events/:region/:id/detail",
	"/api/v1/virtualLives/:region/list",
	"/api/v1/cardEpisodes/:region/list",
	"/api/v1/actionSets/:region/list",
	"/api/v1/honorGroups/:region/list",
	"/api/v1/gachas/:region/list",
	"/api/v1/mysekaiFixtures/:region/list",
	"/api/v1/mysekaiFixtures/:region/filters",
	"/api/v1/mysekaiFixtures/:region/:id",
	"/api/v1/mysekaiMaterials/:region/list",
	"/api/v1/mysekaiMaterials/:region/:id",
	"/api/v1/mysekaiMusicRecords/:region/list",
	"/api/v1/mysekaiMusicRecords/:region/filters",
	"/api/v1/mysekaiShops/:region/list",
	"/api/v1/stamps/:region/list",
}

func registerPublicRoutes(
	v1 *gin.RouterGroup,
	healthHandler *systemhandlers.HealthHandler,
	versionsHandler *systemhandlers.VersionsHandler,
	cardHandler *cardhandlers.CardHandler,
	musicHandler *musichandlers.MusicHandler,
	eventHandler *eventhandlers.EventHandler,
	gameNewsHandler *gamenewshandlers.GameNewsHandler,
	gachaHandler *gachahandlers.GachaHandler,
	lookupHandler *lookuphandlers.LookupHandler,
	virtualLiveHandler *virtuallivehandlers.VirtualLiveHandler,
) {
	v1.GET("/health", healthHandler.Check)
	v1.GET("/versions", versionsHandler.AllRegions)
	v1.GET("/versions/:region", versionsHandler.ByRegion)
	v1.GET("/unitProfiles/regions/:unit/availability", lookupHandler.UnitProfilesAvailableRegionsByUnit)
	v1.GET("/unitProfiles/:region/list", lookupHandler.UnitProfilesList)
	v1.GET("/unitProfiles/:region/:unit/members", lookupHandler.UnitProfileMembers)
	v1.GET("/unitProfiles/:region/:unit", lookupHandler.UnitProfilesByUnit)
	v1.GET("/gameCharacterUnits/regions/:id/availability", lookupHandler.GameCharacterUnitsAvailableRegionsByID)
	v1.GET("/gameCharacterUnits/:region/list", lookupHandler.GameCharacterUnitsList)
	v1.GET("/gameCharacterUnits/:region/:id", lookupHandler.GameCharacterUnitsByID)
	v1.GET("/gameCharacters/regions/:id/availability", lookupHandler.GameCharactersAvailableRegionsByID)
	v1.GET("/gameCharacters/:region/list", lookupHandler.GameCharactersList)
	v1.GET("/gameCharacters/:region/:id/profile", lookupHandler.GameCharacterProfilesByID)
	v1.GET("/gameCharacters/:region/:id", lookupHandler.GameCharactersByID)
	v1.GET("/worldBlooms/:region/list", lookupHandler.WorldBloomsList)
	v1.GET("/character2ds/:region/batch", lookupHandler.Character2DsBatch)
	v1.GET("/character3ds/:region/batch", lookupHandler.Character3DsBatch)
	v1.GET("/unitStories/:region/list", lookupHandler.UnitStoriesList)
	v1.GET("/eventStories/:region/list", lookupHandler.EventStoriesList)
	v1.GET("/characterProfiles/:region/list", lookupHandler.CharacterProfilesList)
	v1.GET("/cardEpisodes/:region/list", lookupHandler.CardEpisodesList)
	v1.GET("/actionSets/:region/list", lookupHandler.ActionSetsList)
	v1.GET("/specialStories/:region/list", lookupHandler.SpecialStoriesList)
	v1.GET("/character2ds/:region/list", lookupHandler.Character2DsList)
	v1.GET("/mobCharacters/:region/list", lookupHandler.MobCharactersList)
	v1.GET("/subGameCharacters/:region/list", lookupHandler.SubGameCharactersList)
	v1.GET("/unitStoryEpisodeGroups/:region/list", lookupHandler.UnitStoryEpisodeGroupsList)
	v1.GET("/areas/:region/list", lookupHandler.AreasList)
	v1.GET("/missions/:region/list", lookupHandler.MissionsList)
	v1.GET("/missions/:region/:family/:id", lookupHandler.MissionByID)
	v1.GET("/missions/:region/:family/", lookupHandler.MissionByID)
	v1.GET("/characterMissionV2ParameterGroups/:region/:id/levels", lookupHandler.CharacterMissionV2ParameterGroupLevels)
	v1.GET("/characterRanks/:region/list", lookupHandler.CharacterRanksList)
	v1.GET("/comics/:region/list", lookupHandler.ComicsList)
	v1.GET("/comics/:region/:id", lookupHandler.ComicsByID)
	v1.GET("/mysekaiPhotoDecorations/:region/list", lookupHandler.MysekaiPhotoDecorationsList)
	v1.GET("/mysekaiPhotoDecorations/:region/:id", lookupHandler.MysekaiPhotoDecorationsByID)
	v1.GET("/mysekaiFixtures/:region/list", lookupHandler.MysekaiFixturesList)
	v1.GET("/mysekaiFixtures/:region/filters", lookupHandler.MysekaiFixtureFilters)
	v1.GET("/mysekaiFixtures/:region/:id", lookupHandler.MysekaiFixturesByID)
	v1.GET("/mysekaiMaterials/:region/list", lookupHandler.MysekaiMaterialsList)
	v1.GET("/mysekaiMaterials/:region/:id", lookupHandler.MysekaiMaterialsByID)
	v1.GET("/mysekaiMusicRecords/:region/list", lookupHandler.MysekaiMusicRecordsList)
	v1.GET("/mysekaiMusicRecords/:region/filters", lookupHandler.MysekaiMusicRecordFilters)
	v1.GET("/mysekaiShops/:region/list", lookupHandler.MysekaiShopsList)
	v1.GET("/stamps/:region/list", lookupHandler.StampsList)
	v1.GET("/honors/:region/list", lookupHandler.HonorsList)
	v1.GET("/honors/:region/:id", lookupHandler.HonorsByID)
	v1.GET("/honorGroups/:region/list", lookupHandler.HonorGroupsList)
	v1.GET("/bondsHonors/:region/list", lookupHandler.BondsHonorsList)
	v1.GET("/bondsHonors/:region/:id", lookupHandler.BondsHonorsByID)
	v1.GET("/boosts/:region/list", lookupHandler.BoostsList)
	v1.GET("/costume2ds/:region/list", lookupHandler.Costume2DsList)
	v1.GET("/costume3ds/:region/list", lookupHandler.Costume3DsList)
	v1.GET("/costume3ds/:region/:id", lookupHandler.Costume3DsByID)
	v1.GET("/costume3dOutfits/:region/list", lookupHandler.Costume3DOutfitsList)
	v1.GET("/costume3dOutfits/:region/:id", lookupHandler.Costume3DOutfitsByID)
	v1.GET("/cards/regions/:id/availability", cardHandler.AvailableRegionsByID)
	v1.GET("/cards/:region/batch", cardHandler.Batch)
	v1.GET("/cards/:region/list", cardHandler.List)
	v1.GET("/cards/:region/:id", cardHandler.ByID)
	v1.GET("/cards/:region/:id/params", cardHandler.ParamsByID)
	v1.GET("/cards/:region/:id/episodes", cardHandler.EpisodesByID)
	v1.GET("/cards/:region/:id/events", cardHandler.EventsByID)
	v1.GET("/cards/:region/:id/gachas", cardHandler.GachaByID)
	v1.GET("/cards/:region/:id/detail", cardHandler.DetailByID)
	v1.GET("/musics/regions/:id/availability", musicHandler.AvailableRegionsByID)
	v1.GET("/musics/:region/list", musicHandler.List)
	v1.GET("/musics/:region/:id/difficulties", musicHandler.DifficultiesByID)
	v1.GET("/musics/:region/:id/vocals", musicHandler.VocalsByID)
	v1.GET("/musics/:region/:id/detail", musicHandler.DetailByID)
	v1.GET("/musics/:region/:id", musicHandler.ByID)
	v1.GET("/events/regions/:id/availability", eventHandler.AvailableRegionsByID)
	v1.GET("/events/:region/current", eventHandler.Current)
	v1.GET("/events/:region/list", eventHandler.List)
	v1.GET("/events/:region/:id/detail", eventHandler.DetailByID)
	v1.GET("/events/:region/:id", eventHandler.ByID)
	v1.GET("/events/:region/:id/break-times", eventHandler.BreakTimesByID)
	v1.GET("/events/:region/:id/bonuses", eventHandler.BonusesByID)
	v1.GET("/events/:region/:id/honor-bonuses", eventHandler.HonorBonusesByID)
	v1.GET("/events/:region/:id/cards", eventHandler.CardsByID)
	v1.GET("/events/:region/:id/musics", eventHandler.MusicsByID)
	v1.GET("/events/:region/:id/rewards", eventHandler.RewardsByID)
	v1.GET("/game-news/:region/list", gameNewsHandler.List)
	v1.GET("/gachas/regions/:id/availability", gachaHandler.AvailableRegionsByID)
	v1.GET("/gachas/:region/list", gachaHandler.List)
	v1.GET("/gachas/:region/:id/rate-choice-wishes", gachaHandler.RateChoiceWishesByID)
	v1.GET("/gachas/:region/:id", gachaHandler.ByID)
	v1.GET("/virtualLives/regions/:id/availability", virtualLiveHandler.AvailableRegionsByID)
	v1.GET("/virtualLives/:region/list", virtualLiveHandler.List)
	v1.GET("/virtualLives/:region/:id/items", virtualLiveHandler.ItemsByID)
	v1.GET("/virtualLives/:region/:id/schedules", virtualLiveHandler.SchedulesByID)
	v1.GET("/virtualLives/:region/:id/setlists", virtualLiveHandler.SetlistsByID)
	v1.GET("/virtualLives/:region/:id", virtualLiveHandler.ByID)
}
