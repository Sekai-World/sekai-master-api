package http

import (
	"github.com/gin-gonic/gin"

	"sekai-master-api/internal/transport/http/edgecache"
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

// edgeCacheRoutes classifies every public GET route for the edge cache
// headers (docs/api.md, "Caching Headers").
// TestEdgeCacheRoutesClassifyEveryPublicGETRoute fails for a public GET route
// that is missing here, and for an entry that is not a registered route.
//
// Live: answers that follow schedules (events, gachas, virtual lives, news,
// versions) and answers that read other regions. Catalogue: everything that
// changes only with this region's sync. Time-dependent answers in either tier
// are also bounded by cachehint.ValidUntil.
//
// AcrossRegions marks the answers that read other regions' data or sync
// state, so they are also tagged region-all (docs/api.md, "Caching
// Headers"): every availability route and /versions (all regions), the music
// list (availableRegions, and JP decides regionLimited), the event detail
// (availableRegions on the event and its musics, and reward boxes that fall
// back to JP), event musics (availableRegions), and event rewards (reward
// boxes that fall back to JP).
var edgeCacheRoutes = map[string]edgecache.Policy{
	// Never: reports this pod's database and startup state.
	"/api/v1/health": edgecache.Never,
	// Never: identifies the serving build; a rollout must show at once.
	"/api/v1/build-info": edgecache.Never,

	"/api/v1/versions":                                             edgecache.Live.AcrossRegions(),
	"/api/v1/versions/:region":                                     edgecache.Live,
	"/api/v1/unitProfiles/regions/:unit/availability":              edgecache.Live.AcrossRegions(),
	"/api/v1/unitProfiles/:region/list":                            edgecache.Catalogue,
	"/api/v1/unitProfiles/:region/:unit/members":                   edgecache.Catalogue,
	"/api/v1/unitProfiles/:region/:unit":                           edgecache.Catalogue,
	"/api/v1/gameCharacterUnits/regions/:id/availability":          edgecache.Live.AcrossRegions(),
	"/api/v1/gameCharacterUnits/:region/list":                      edgecache.Catalogue,
	"/api/v1/gameCharacterUnits/:region/:id":                       edgecache.Catalogue,
	"/api/v1/gameCharacters/regions/:id/availability":              edgecache.Live.AcrossRegions(),
	"/api/v1/gameCharacters/:region/list":                          edgecache.Catalogue,
	"/api/v1/gameCharacters/:region/:id/profile":                   edgecache.Catalogue,
	"/api/v1/gameCharacters/:region/:id":                           edgecache.Catalogue,
	"/api/v1/worldBlooms/:region/list":                             edgecache.Catalogue,
	"/api/v1/character2ds/:region/batch":                           edgecache.Catalogue,
	"/api/v1/character3ds/:region/batch":                           edgecache.Catalogue,
	"/api/v1/unitStories/:region/list":                             edgecache.Catalogue,
	"/api/v1/eventStories/:region/list":                            edgecache.Catalogue,
	"/api/v1/characterProfiles/:region/list":                       edgecache.Catalogue,
	"/api/v1/cardEpisodes/:region/list":                            edgecache.Catalogue,
	"/api/v1/actionSets/:region/list":                              edgecache.Catalogue,
	"/api/v1/specialStories/:region/list":                          edgecache.Catalogue,
	"/api/v1/character2ds/:region/list":                            edgecache.Catalogue,
	"/api/v1/mobCharacters/:region/list":                           edgecache.Catalogue,
	"/api/v1/subGameCharacters/:region/list":                       edgecache.Catalogue,
	"/api/v1/unitStoryEpisodeGroups/:region/list":                  edgecache.Catalogue,
	"/api/v1/areas/:region/list":                                   edgecache.Catalogue,
	"/api/v1/missions/:region/list":                                edgecache.Catalogue,
	"/api/v1/missions/:region/:family/:id":                         edgecache.Catalogue,
	"/api/v1/missions/:region/:family/":                            edgecache.Catalogue,
	"/api/v1/characterMissionV2ParameterGroups/:region/:id/levels": edgecache.Catalogue,
	"/api/v1/characterRanks/:region/list":                          edgecache.Catalogue,
	"/api/v1/comics/:region/list":                                  edgecache.Catalogue,
	"/api/v1/comics/:region/:id":                                   edgecache.Catalogue,
	"/api/v1/mysekaiPhotoDecorations/:region/list":                 edgecache.Catalogue,
	"/api/v1/mysekaiPhotoDecorations/:region/:id":                  edgecache.Catalogue,
	"/api/v1/mysekaiFixtures/:region/list":                         edgecache.Catalogue,
	"/api/v1/mysekaiFixtures/:region/filters":                      edgecache.Catalogue,
	"/api/v1/mysekaiFixtures/:region/:id":                          edgecache.Catalogue,
	"/api/v1/mysekaiMaterials/:region/list":                        edgecache.Catalogue,
	"/api/v1/mysekaiMaterials/:region/:id":                         edgecache.Catalogue,
	"/api/v1/mysekaiMusicRecords/:region/list":                     edgecache.Catalogue,
	"/api/v1/mysekaiMusicRecords/:region/filters":                  edgecache.Catalogue,
	"/api/v1/mysekaiShops/:region/list":                            edgecache.Catalogue,
	"/api/v1/stamps/:region/list":                                  edgecache.Catalogue,
	"/api/v1/honors/:region/list":                                  edgecache.Catalogue,
	"/api/v1/honors/:region/:id":                                   edgecache.Catalogue,
	"/api/v1/honorGroups/:region/list":                             edgecache.Catalogue,
	"/api/v1/bondsHonors/:region/list":                             edgecache.Catalogue,
	"/api/v1/bondsHonors/:region/:id":                              edgecache.Catalogue,
	"/api/v1/boosts/:region/list":                                  edgecache.Catalogue,
	"/api/v1/costume2ds/:region/list":                              edgecache.Catalogue,
	"/api/v1/costume3ds/:region/list":                              edgecache.Catalogue,
	"/api/v1/costume3ds/:region/:id":                               edgecache.Catalogue,
	"/api/v1/costume3dOutfits/:region/list":                        edgecache.Catalogue,
	"/api/v1/costume3dOutfits/:region/:id":                         edgecache.Catalogue,
	"/api/v1/cards/regions/:id/availability":                       edgecache.Live.AcrossRegions(),
	"/api/v1/cards/:region/batch":                                  edgecache.Catalogue,
	"/api/v1/cards/:region/list":                                   edgecache.Catalogue,
	"/api/v1/cards/:region/:id":                                    edgecache.Catalogue,
	"/api/v1/cards/:region/:id/params":                             edgecache.Catalogue,
	"/api/v1/cards/:region/:id/episodes":                           edgecache.Catalogue,
	"/api/v1/cards/:region/:id/events":                             edgecache.Catalogue,
	"/api/v1/cards/:region/:id/gachas":                             edgecache.Catalogue,
	"/api/v1/cards/:region/:id/detail":                             edgecache.Catalogue,
	"/api/v1/musics/regions/:id/availability":                      edgecache.Live.AcrossRegions(),
	"/api/v1/musics/:region/list":                                  edgecache.Live.AcrossRegions(),
	"/api/v1/musics/:region/:id/difficulties":                      edgecache.Catalogue,
	"/api/v1/musics/:region/:id/vocals":                            edgecache.Catalogue,
	"/api/v1/musics/:region/:id/detail":                            edgecache.Catalogue,
	"/api/v1/musics/:region/:id":                                   edgecache.Catalogue,
	"/api/v1/events/regions/:id/availability":                      edgecache.Live.AcrossRegions(),
	"/api/v1/events/:region/current":                               edgecache.Live,
	"/api/v1/events/:region/list":                                  edgecache.Live,
	"/api/v1/events/:region/:id/detail":                            edgecache.Live.AcrossRegions(),
	"/api/v1/events/:region/:id":                                   edgecache.Live,
	"/api/v1/events/:region/:id/break-times":                       edgecache.Live,
	"/api/v1/events/:region/:id/bonuses":                           edgecache.Live,
	"/api/v1/events/:region/:id/honor-bonuses":                     edgecache.Live,
	"/api/v1/events/:region/:id/cards":                             edgecache.Live,
	"/api/v1/events/:region/:id/musics":                            edgecache.Live.AcrossRegions(),
	"/api/v1/events/:region/:id/rewards":                           edgecache.Live.AcrossRegions(),
	"/api/v1/game-news/:region/list":                               edgecache.Live,
	"/api/v1/gachas/regions/:id/availability":                      edgecache.Live.AcrossRegions(),
	"/api/v1/gachas/:region/list":                                  edgecache.Live,
	"/api/v1/gachas/:region/:id/rate-choice-wishes":                edgecache.Live,
	"/api/v1/gachas/:region/:id":                                   edgecache.Live,
	"/api/v1/virtualLives/regions/:id/availability":                edgecache.Live.AcrossRegions(),
	"/api/v1/virtualLives/:region/list":                            edgecache.Live,
	"/api/v1/virtualLives/:region/:id/items":                       edgecache.Live,
	"/api/v1/virtualLives/:region/:id/schedules":                   edgecache.Live,
	"/api/v1/virtualLives/:region/:id/setlists":                    edgecache.Live,
	"/api/v1/virtualLives/:region/:id":                             edgecache.Live,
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
