# API Reference

All public API routes use the `/api/v1` prefix. Non-admin GET APIs are public by default.

Swagger UI is available only in `development` and `test`:

- `GET /docs/index.html`
- `GET /docs/openapi.json`

## Public Endpoints

- `GET /api/v1/health`
- `GET /api/v1/versions`
- `GET /api/v1/versions/:region`
- `GET /api/v1/unitProfiles/regions/:unit/availability`
- `GET /api/v1/unitProfiles/:region/list?page=1&page_size=20`
- `GET /api/v1/unitProfiles/:region/:unit`
- `GET /api/v1/unitProfiles/:region/:unit/members`
- `GET /api/v1/gameCharacterUnits/regions/:id/availability`
- `GET /api/v1/gameCharacterUnits/:region/list?page=1&page_size=20`
- `GET /api/v1/gameCharacterUnits/:region/:id`
- `GET /api/v1/gameCharacters/regions/:id/availability`
- `GET /api/v1/gameCharacters/:region/list?page=1&page_size=20`
- `GET /api/v1/gameCharacters/:region/:id`
- `GET /api/v1/comics/:region/list?page=1&page_size=20`
- `GET /api/v1/comics/:region/:id`
- `GET /api/v1/mysekaiPhotoDecorations/:region/list?page=1&page_size=20`
- `GET /api/v1/mysekaiPhotoDecorations/:region/:id`
- `GET /api/v1/mysekaiFixtures/:region/list?page=1&page_size=20&name=<kw>&main_genre_id=<ids>&sub_genre_id=<ids>&tag_id=<ids>&sort_by=id|seq|name&sort_order=asc|desc`
- `GET /api/v1/mysekaiFixtures/:region/filters`
- `GET /api/v1/mysekaiFixtures/:region/:id`
- `GET /api/v1/mysekaiMaterials/:region/list?page=1&page_size=20&material_type=<types>`
- `GET /api/v1/mysekaiMaterials/:region/:id`
- `GET /api/v1/mysekaiMusicRecords/:region/list?page=1&page_size=20&track_type=music|music_sound_track&sound_track_category_id=<ids>&name=<kw>&spoiler=true`
- `GET /api/v1/mysekaiMusicRecords/:region/filters`
- `GET /api/v1/mysekaiShops/:region/list?page=1&page_size=20&shop_type=material|tool`
- `GET /api/v1/stamps/:region/list?page=1&page_size=20&name=<kw>&category=character|bond|text|other&source=shop|exchange|live|rank|bond|crystal|other&character_id=<ids>&spoiler=true&sort_by=id|seq&sort_order=asc|desc`
- `GET /api/v1/honors/:region/list?page=1&page_size=20`
- `GET /api/v1/honors/:region/:id`
- `GET /api/v1/bondsHonors/:region/list?page=1&page_size=20&game_character_ids=1,2`
- `GET /api/v1/bondsHonors/:region/:id`
- `GET /api/v1/boosts/:region/list?page=1&page_size=20`
- `GET /api/v1/masterLessons/:region/list?page=1&page_size=20`
- `GET /api/v1/costume2ds/:region/list?page=1&page_size=20&has_spine=true`
- `GET /api/v1/costume3ds/:region/list?page=1&page_size=20`
- `GET /api/v1/costume3ds/:region/:id`
- `GET /api/v1/costume3dOutfits/:region/list?page=1&page_size=20&name=<kw>&character_id=<ids>&rarity=<values>&spoiler=true&sort_by=id|name|publishedAt&sort_order=asc|desc`
- `GET /api/v1/costume3dOutfits/:region/:id?spoiler=true` (`publishedAt` is omitted when the only dates are from before the game launched, which are placeholders)
- `GET /api/v1/missions/:region/list?family=storyMissions|characterMissionV2s|normalMissions&page=1&page_size=20`
- `GET /api/v1/missions/:region/:family/:id`
- `GET /api/v1/cards/:region/list?page=1&page_size=20`
- `GET /api/v1/cards/:region/batch?ids=1,2,3` (up to 100 positive integer IDs; missing cards are omitted and items preserve first-seen request order)
- `GET /api/v1/cards/:region/:id`
- `GET /api/v1/cards/:region/:id/params`
- `GET /api/v1/cards/:region/:id/episodes`
- `GET /api/v1/musics/:region/list?page=1&page_size=20&spoiler=true&regionLimited=true|false&sort_by=<field>&sort_order=asc|desc`
- `GET /api/v1/musics/regions/:id/availability`
- `GET /api/v1/musics/:region/:id/difficulties`
- `GET /api/v1/musics/:region/:id/vocals?spoiler=true`
- `GET /api/v1/musics/:region/:id/detail?spoiler=true`
- `GET /api/v1/musics/:region/:id`
- `GET /api/v1/gachas/:region/list?page=1&page_size=20&ongoing=true&card_id=<id,...>&sort_by=id|startAt&sort_order=asc|desc`
- `GET /api/v1/events/:region/current`
- `GET /api/v1/events/:region/list?page=1&page_size=20&id=<id>&name=<kw>&unit=<kw>&event_type=<kw>&attr=<attr,...>&sort_by=id|startAt&sort_order=asc|desc`
- `GET /api/v1/events/:region/:id`
- `GET /api/v1/events/:region/:id/detail`
- `GET /api/v1/events/:region/:id/musics`
- `GET /api/v1/events/:region/:id/rewards`
- `GET /api/v1/events/:region/:id/honor-bonuses`
- `GET /api/v1/virtualLives/:region/list?page=1&page_size=20&id=<id>&name=<kw>&virtual_live_type=<kw>&character=<gameCharacterId,...>&sort_by=id|startAt&sort_order=asc|desc`
- `GET /api/v1/virtualLives/:region/:id`
- `GET /api/v1/virtualLives/:region/:id/items`
- `GET /api/v1/virtualLives/:region/:id/schedules`
- `GET /api/v1/virtualLives/:region/:id/setlists`
- `GET /api/v1/search/:region?q=<text>&type=musics|cards|events&page=1&page_size=5&spoiler=true` (with `type`, also that kind's list filters and sort)

List endpoints hide spoiler content by default. Pass `spoiler=true` to include records with a future `releaseAt` or `startAt`.

Search (`/search/:region`) finds musics, cards, and events by name in any
language. `q` (required, trimmed, at most 100 characters) is a case-insensitive
substring, normalized like the lists' `name` filters, of a music's `title` or
`pronunciation`, a card's `prefix`, or an event's `name`. A record matches when
its name matches in the region or in any successfully synced region under the
same ID, so `search/tw?q=happy synthesizer` finds the TW record of the song EN
calls that; an ID the region lacks is not returned, and regions that are not
successfully synced are not matched. Without `type` the answer holds `musics`,
`cards`, and `events`; `type` keeps one of them. Each holds `items`, the same
items as that kind's list, and `pagination`; `page` and `page_size` (default
5, 1 to 100) apply to each kind. Items are newest first (`publishedAt`,
`releaseAt`, `startAt`, then `id`, descending), and spoilers are hidden as in
the lists unless `spoiler=true`. The region must be ready for each requested
kind (`503 REGION_DATA_NOT_READY` otherwise); other values return
`400 INVALID_REQUEST`. Names are matched in the `musics`, `cards`, and `events`
search projections of every region (the ID, names, order time, and spoiler
times only), read concurrently, and only the page's records are read in full,
with one `GetByIDs` per kind.

With `type`, search also takes that kind's list filters and `sort_by` /
`sort_order`, with the list's names, values, validation, and `400` errors:

- `musics`: `category`, `composer`, `arranger`, `lyricist`, `tag`,
  `playLevel` (or `play_level`, `level`), `hasAppend`, `regionLimited`, and
  the sorts, including `masterLevel` and `appendLevel`.
- `cards`: `unit`, `character`, `skill`, `cardType` (the card list's `type`,
  renamed because `type` picks the kind), `attr`, `rarity`, `supportUnit`,
  `has3dmvCutIn`, and the sorts.
- `events`: `id`, `unit`, `event_type`, `attr`, and the sorts.

`name` is a `400` (`q` is the search text). So is any of these parameters
without `type`, or one that the requested kind's list does not take. A
parameter counts as set when it has a non-blank value, as in the lists. The
answer holds the kind's list items for those filters and that sort, kept to
the records whose names match `q`, with the same pagination. With `sort_by`,
they are ordered as the list orders them. Without it, they stay newest first.
The filtering and sorting run the list handlers' own code
(`ParseListQuery` / `ApplyListQuery` in each handler package) on the matched
records only:
- musics and events: one `GetByIDs` of the matched records.
- cards: the matched rows of the `cards` list projection, which the card list
  filters.

Lookups that a filter reads in full, such as music tags or difficulties, are
read as the list reads them.

An unfiltered, unsorted music or event list that hides spoilers pages the
`musics` or `events` list projection and reads only the page's records. A
page's related reads (difficulties, tags, vocals, and so on for musics; story
units and unit profiles for events; rarities, supplies, skills, and characters
for cards) run concurrently, one batched read per entity.

Music detail `vocals` and the vocals endpoint's `items` add a required, nullable
`name` to each character object in `characters` and existing `overrideCharas`.
The original fields and order are retained; absent `overrideCharas` stays absent.
Character records are batch-read per entity from the same region, without
mutating stored vocal records. Missing names do not fail the response; actual
store read errors retain `MUSIC_QUERY_ERROR`. See the workspace
[vocal character ID namespaces](../../docs/game-data-knowledge/music.md#vocal-角色-id-命名空间)
for master-data relationships and the JP 812 example. This adds no public
`outsideCharacters` endpoint or request-time upstream fetches.

Music list `sort_by` accepts `id`, `seq`, `title`, `pronunciation`, `lyricist`,
`composer`, `arranger`, `assetbundleName`, `publishedAt`, `fillerSec`,
`dancerCount`, `selfDancerPosition`, `masterLevel`, and `appendLevel`.
`masterLevel` and `appendLevel` order by the `playLevel` of the song's `master`
or `append` difficulty, read from the `musicdifficulties` list projection;
`sort_order` applies to the level, songs without that difficulty go last in
both orders, and ties go by `publishedAt` descending, then `id` ascending.

Music region availability: `GET /api/v1/musics/regions/:id/availability` returns
`regions`, the regions whose current sync status is `success` and whose
`musics` hold the ID, and `regionLimited`. Music list items carry the same pair
as `availableRegions` and `regionLimited`; both are always present.
`regionLimited` is `true` when JP is successfully synced and holds musics, has
no music with the ID, and another successfully synced region has it (a song
that exists only on overseas servers). It is `false` otherwise, including for
a JP-only song and for an ID no region has. It is `null` while JP is not
successfully synced or holds no `musics` records, so a JP re-sync or an empty
JP store never marks every song as limited; while JP re-syncs, its previous
successful sync still counts, as for every read. The list filter
`regionLimited=true|false` combines with the other filters, sorting, and
pagination (totals count the filtered list); while JP's answer is `null` it
returns `503 REGION_DATA_NOT_READY`. Region membership is read in one store
statement over the stored order keys of each region's `musics` entity
(`ExistingRecordKeys`), not with one record read per region: for the page, or,
with the filter, once for every music the filter sees, and the page's items
reuse that read. Because the list depends on every region's sync status and
data, not only on the requested region's, the response cache keys it by every
region's revision and bypasses itself while any region is syncing
(docs/postgres-master-data-store.md, "Caching"). The availability route has
no region to key by and stays out of the response cache.

Music list items always carry `vocalCharacterIds`: the distinct
`game_character` IDs from the `characters` and `overrideCharas` of every
`musicVocals` record of the music, as strings sorted numerically. An entry
without `characterType` counts as `game_character`; outside characters, and
entries whose `characterType` is null, non-string or unknown, are left out,
because their IDs belong to other namespaces. A music without vocals carries
`[]`, as do `difficulties` and `tags` when it has none. The vocals are read in
one indexed store read per page.

Music vocals that are not published yet are spoilers. A new vocal of an
already published music, such as an Another Vocal, is synced days before its
`archivePublishedAt`. Unless `spoiler=true`, the list's `vocalCharacterIds`,
the vocals endpoint's `items`, and detail `vocals` leave out every vocal whose
`archivePublishedAt` is in the future; a vocal without the field counts as
published. The vocals and detail endpoints accept `spoiler` for this alone:
they still return a music that is not published yet. Each of these reads
reports the first hidden vocal's `archivePublishedAt` through
`cachehint.ValidUntil`, since the answer changes then.

Generic master-data lookup lists and the `boosts`, `masterLessons`, `comics`, `costume2ds`, `mysekaiPhotoDecorations`, MySekai fixture, material, music record, and shop, `honors`, and `bondsHonors` lists accept a positive `page` and a `page_size` from 1 to 100 (default 20). Requests with `page_size` greater than 100 return `400 INVALID_REQUEST`.

Comics are the `tips` records that carry an `assetbundleName`; text tips are left out of the list, and their IDs return `404 COMIC_NOT_FOUND`. Lists read the `tips` projection and are sorted by `id`. Responses expose only `id`, `title`, `assetbundleName`, and, when present, `fromUserRank` and `toUserRank`.

MySekai photo decoration responses expose only `id`, `seq`, `name`, `description`, and `assetbundleName`. Honor responses expose the stable honor fields, normalized `levels`, and an optional same-region `group` looked up from `honorgroups`; missing groups are omitted, and no cross-region fallback is used. Honor list group lookups are deduplicated within the current page. Unknown upstream fields are not returned.

Bonds honor responses expose only `id`, `seq`, `bondsGroupId`, `gameCharacterUnitId1`, `gameCharacterUnitId2`, `honorRarity`, `name`, `pronunciation`, `description`, `configurableUnitVirtualSinger`, normalized `levels` (`id`, `bondsHonorId`, `level`, and `description`), and same-region associations; missing fields are omitted. The optional `bondsGroup` exposes only `groupId`, `characterId1`, and `characterId2`, matched by `bondsHonors.bondsGroupId` to `bonds.groupId` (not `bonds.id`). `characterUnit1`/`characterUnit2` expose only `id`, `gameCharacterId`, and `unit`, matched to `gamecharacterunits.id`. Missing associations are omitted. Lists default to `seq ASC` with `id ASC` tie-breaking, support exact positive `bonds_group_id`, `game_character_unit_id1`, and `game_character_unit_id2` filters, and paginate only after projection, filtering, and sorting. The optional `game_character_ids` filter accepts exactly two different positive underlying game character IDs, resolves them through each honor's two `gamecharacterunits` associations, and matches the pair without order sensitivity; records with either unresolved unit association do not match. It combines with the existing filters using AND. `sort_by` accepts `id`, `seq`, `bondsGroupId`, `gameCharacterUnitId1`, `gameCharacterUnitId2`, `honorRarity`, or `name`; `sort_order` accepts `asc` or `desc`. Unknown or malformed query parameters return `400 INVALID_REQUEST`.

MySekai fixture (furniture) lists read the `mysekaifixtures` list projection and keep stored order unless sorted. `name` is a case-insensitive substring of the name or its reading; `main_genre_id` and `sub_genre_id` keep fixtures in any listed genre; `tag_id` keeps fixtures that carry every listed tag, read from the fixture's `mysekaiFixtureTagGroup` slots (`tagIds`, in slot order). The filters endpoint returns the main genres, each with its sub-genres, and the `series`, `unit`, and `game_character` tags that at least one fixture uses; other tags (`none`) mostly repeat a fixture's own name and are not offered as filters. For `game_character` tags, `externalId` is the game character ID. The detail joins same-region `mysekaiFixtureMainGenres`, `mysekaiFixtureSubGenres`, and `mysekaiFixtureTags`; the blueprint whose `mysekaiCraftType` is `mysekai_fixture` and `craftTargetId` is the fixture, with its `mysekaiBlueprintMysekaiMaterialCosts` in `seq` order; `mysekaiFixtureOnlyDisassembleMaterials` as `disassembleMaterials`; and `mysekaiFixtureGameCharacterGroupPerformanceBonusId` resolved through `mysekaiFixtureGameCharacterGroupPerformanceBonuses` and `mysekaiFixtureGameCharacterGroups` (`groupId`) to `characterBonus`. Missing associations are omitted.

MySekai material lists read the `mysekaimaterials` list projection in stored order; `material_type` is a comma-separated list of `mysekaiMaterialType` values. Each material carries the `mysekaiSites` named by `mysekaiSiteIds` and the game characters from `mysekaiMaterialGameCharacterRelations`. The detail adds `usedBy`: the fixtures whose blueprints cost the material and the quantity one craft costs, in fixture ID order; blueprints crafting tools or canvases are left out.

Stamp lists read the `stamps` list projection in stored order. Each stamp carries `characterIds`, the game characters in its `characterId1`–`characterId5` slots (the game reads up to five; JP data fills two; a stamp that fills none gets the character of its `gameCharacterUnitId`, which is how the character-name text stamps name theirs), and a derived `category`: `text` for `text` and `cheerful_carnival_message` stamps, otherwise `bond` for two or more characters, `character` for one, and `other` for none. `category` is a comma-separated filter over these; `character_id` is a comma-separated list the stamp must all contain; `name` is a case-insensitive substring of the stamp name. Stamps whose `archivePublishedAt` is in the future are hidden unless `spoiler=true`, and the response cache learns when the first of them is published. `source` is a comma-separated filter by where a stamp comes from, read from the purpose of the resource box that rewards it: `shop` (`shop_item`), `exchange` (`material_exchange`), `live` (`virtual_live_reward`), `rank` (`character_rank_reward`), `bond` (`bonds_reward`), `crystal` (`billing_shop_item`), and `other` for a stamp with none of those purposes (gifts, login bonuses, episode rewards, or no box). A stamp can come from several sources. The boxes are found through reverse indexes (`resourceboxes` by `details[resourceType+resourceId]` where a region embeds the details, `resourceboxdetails` by `resourceType,resourceId` where it keeps them in rows), read once for the stamps left after the other filters; a request without `source` reads neither. `archiveDisplayType` is not applied: the game's own archive hides `none` stamps (the text and Cheerful Carnival ones) and `hide` stamps until owned, which a reference list has no owner state for.

MySekai shop lists read the secret shop (`mysekaiShops`, JP 7.0.0 and later) through its `mysekaishops` list projection in stored order; `shop_type` is a comma-separated list of `mysekaiShopType` values (`material`, `tool`). Each item carries its `mysekaiShopCosts` (by the `mysekaiShopId` relation index, in `seq` order) and, as `resources`, the details of its `resourceBoxId` box read with purpose `mysekai_shop`, since box IDs repeat across purposes. Each resource is joined to `mysekaiMaterials` or `mysekaiTools` by `resourceId` for its name, description, type, and icon `assetbundleName` (a material's `iconAssetbundleName`, a tool's `assetbundleName`). `mysekaiShopExchangeLimitType` is `none` or `limited_per_mysekai_colorful_pass`, which caps purchases at `mysekaiShopExchangeLimitValue` per World Pass period. A region without the table returns an empty list.

MySekai music record lists join each `mysekaiMusicRecords` row to its song (`musics`, for `mysekaiMusicTrackType: music`) or sound track (`musicSoundTracks`, for `music_sound_track`) by `externalId`, through their list projections; records whose song or sound track is missing are omitted, and records of songs with a future `publishedAt` are hidden unless `spoiler=true`. `sound_track_category_id` keeps sound-track records in any listed `musicSoundTrackCategoryId`, and `name` matches the song or sound-track title. The filters endpoint returns the sound-track categories that at least one sound-track record uses.

The `boosts` list returns the live bonus boosts in `costBoost` order, read from the `boosts` list projection. `costBoost` is the number of live bonus one live consumes and `eventPointRate` is the multiplier of its event points. Items always carry `costBoost` and `eventPointRate`; `id`, `isEventOnly`, `expRate`, `rewardRate`, `livePointRate`, and `bondsExpRate` appear only when the region's record has them (TW, KR, and CN records have no `id`, `isEventOnly`, or `livePointRate`). Every rate is an integer; a record without a non-negative integer `costBoost` or without an integer `eventPointRate` is omitted, and another rate that is not an integer is left out of its item. The list does not filter on `isEventOnly`.

The `masterLessons` list returns what each master rank of a card rarity adds to a card's three stats, in rarity order (`rarity_1` to `rarity_4`, then `rarity_birthday`, then any other by name) and then `masterRank`, read from the `masterlessons` list projection. Each item carries `cardRarityType`, `masterRank`, and the integer `power1BonusFixed`, `power2BonusFixed`, and `power3BonusFixed` (performance, technique, stamina); `characterRankExp` appears only when the region's record has it (JP). The bonus of one rank is not cumulative: a card at master rank N gains the sum of its rarity's rows from 1 to N. A record without a rarity, a positive integer `masterRank`, or all three integer bonuses is omitted; costs and rewards are not returned.

The `costume2ds` list returns the 2D costumes in `id` order, read from the `costume2ds` list projection. Items expose only `id`, `fromMmddhh`, `toMmddhh`, and, when present, `character2dId`, `costume2dGroupId`, `live2dAssetbundleName`, and `spineAssetbundleName` (the Spine chibi model). `has_spine=true` keeps only the costumes with a `spineAssetbundleName`, before paging; several costumes can share one Spine model, and the list does not deduplicate them.

Costume3D endpoints normalize embedded costume/group fields and fill only missing fields from `costume3dgroups` in the same region; a missing group does not remove the costume. Responses expose only typed stable fields (`id`, `groupId`, `colorId`, `partType`, `seq`, `name`, `designer`, `characterId`, `rarity`, `type`, `assetbundleName`, and `publishedAt`, in epoch milliseconds). Costume3D lists accept `page_size` from 1 to 100 (default 20).

Costume3D outfit endpoints group the normalized costumes by name into one outfit per name across every character who has it, because a `costume3dGroupId` is only one character's version (JP has about 16,700 groups but about 1,100 names, with up to 26 characters per name). A costume without a name is grouped by its group. An outfit's `id` is its lowest costume ID. Items carry `name`, `designer`, `rarity`, `type`, `characterIds`, `colorIds`, `partTypes`, `thumbnailAssetbundleName` (the lowest-ID body), and `publishedAt`, the earliest `archivePublishedAt` or else `publishedAt`, in epoch milliseconds. `character_id` keeps outfits with any listed character. Costumes with `archiveDisplayType: none` are not outfits (the "not set" and virtual live expression placeholders) and are never returned. Costumes with a future publish time are hidden unless `spoiler=true`, costume by costume, and the response cache learns when the first of them is published. The by-ID route adds `colors` (`id`, `name`, from the costume or else `costume3dColors`) and `costumes` (`id`, `groupId`, `colorId`, `partType`, `characterId`, `thumbnailAssetbundleName`, `howToObtain`). `thumbnailAssetbundleName` is the file under `thumbnail/costume/`: `assetbundleName` where it is a name (JP, EN), otherwise `cos{number}_{part}` plus `_01`–`_03` for the other colors, where `number` is a numeric `assetbundleName` (TW, KR, and CN's own costumes) or the costume ID's thousands (their costumes shared with JP). Outfits are computed per request from the `costume3ds` and `costume3dgroups` list projections, and both routes are in the response cache allowlist.

Mission endpoints allow only the explicit `storyMissions`, `characterMissionV2s`, and `normalMissions` families. They use typed family-specific projections and omit unknown upstream fields. Lists support positive `id` and `event_id` filters; `character_id` is supported only for `characterMissionV2s`. `sort_by` and `sort_order=asc|desc` are validated per family, and pagination is applied after normalization. Reward references are typed and keep `status: unresolved` when a resource-box purpose or unique same-region relationship cannot be established. Resource-box IDs are shared across purposes, so a reference without its own purpose prefers the family's purpose: story missions (which store only a top-level `resourceBoxId`) use `story_mission`, reward entries whose `missionType` ends in `_mission` use `mission_reward`, and normal mission rewards stored as bare box-ID groups (TW/KR/CN `[[5]]`) also use `mission_reward`; when no box of that purpose matches, the ID-only match still applies. Character ranks also carry `totalExp`, the cumulative character rank EXP to reach that rank, from the same-region `levels` records with `levelType: character` (JP 175 ranks, other regions 160; KR values differ). Where a resource box does not embed `details` (TW/KR/CN), mission and character-rank rewards join them from `resourceboxdetails` by `(resourceBoxPurpose, resourceBoxId)`. Reward details for gacha tickets, materials, skill practice tickets, boost items, MySekai materials and tools, stamps, and virtual live archive items also carry the item's same-region `resourceName` (the same flat fields appear on event ranking and virtual live reward details), joined from `gachatickets`, `materials`, `skillpracticetickets`, `boostitems`, `mysekaiMaterials`, `mysekaiTools`, `stamps`, and `virtualLiveTransitionItems` by `resourceId`; all but materials, skill practice tickets, and boost items add `resourceAssetbundleName`, which their icon path needs (`thumbnail/gacha_ticket/{assetbundleName}.webp`, `mysekai/thumbnail/material/{iconAssetbundleName}.webp`, `mysekai/thumbnail/tool/{assetbundleName}.webp`, `stamp/{assetbundleName}/{assetbundleName}.webp`, `thumbnail/virtual_live_transition_item/{assetbundleName}.webp`). Stamp bundles do not follow stamp IDs. Resource boxes and details are read through their relation indexes (`ListByIndex`) and these item entities with `GetByIDs`, per request and only for the records the request references (see [Master Data](master-data.md#keys-indexes-and-projections)); no cross-region fallback is used.

The unit profile members endpoint resolves the unit profile using the trimmed, normalized `unit` value and returns an `items` envelope. Each usable member includes the membership `id`, `gameCharacterId`, `unit`, `colorCode`, and joined character fields when present: `firstName`, `givenName`, `firstNameEnglish`, `givenNameEnglish`, and `resourceId`. Items are ordered by ascending numeric `gameCharacterId`. Membership records whose referenced game character is missing are excluded.

Event music items, from `GET /api/v1/events/:region/:id/musics` and in the
event detail's `musics.items`, carry a required `availableRegions`: the
regions whose current sync status is `success` and whose `musics` hold the
item's `musicId`, sorted, with the same meaning as `availableRegions` on music
list items (a region that is not successfully synced, or holds no `musics`, is
left out; an ID no region holds gets `[]`). They do not carry `regionLimited`.
All of the event's music IDs are checked in one `ExistingRecordKeys` store
statement after one sync-status read; an event without musics skips both.
Unknown availability never fails the request; a store read error returns
`500 EVENT_QUERY_ERROR`, as other event music reads do. The musics route is
not in the response cache allowlist. The cached event detail is keyed by every
region's revision, like the music list, so its `availableRegions` follow any
region's completed sync.

Event list filters are optional and matched together. `id` is an exact match; `name`, `unit`, and `event_type` are case-insensitive partial matches. `unit` and `event_type` accept comma-separated multiple values, and `unit` is matched against `eventStoryUnits.unit`. `attr` takes comma-separated card attributes (`cute`, `cool`, `pure`, `happy`, `mysterious`, case-insensitive) and keeps the events whose deck bonus (`eventDeckBonuses.cardAttr`) is one of them, read through the `eventdeckbonuses` `cardAttr` index; World Link events have no attribute bonus and never match.

Virtual Live list filters are optional and matched together. `id` is an exact numeric match; `name` is a case-insensitive (trimmed) substring match; `virtual_live_type` is a comma-separated list of virtual live types combined with OR within the parameter and AND combined with other filters. `character` takes comma-separated numeric game character IDs (`400 INVALID_REQUEST` otherwise) and keeps the lives where any unit version of any of them performs: the IDs map to `gameCharacterUnits` through its `gameCharacterId` index, and the unit IDs to lives through the `virtuallives` `virtualLiveCharacters.gameCharacterUnitId` index. `sort_by` accepts `id` or `startAt`; `sort_order` accepts `asc` or `desc`. Filtered, sorted, and spoiler-hidden lists read the `virtuallives` list projection, never the full records. The dedicated detail sub-resources (`/items`, `/schedules`, `/setlists`) and `/regions/:id/availability` are also available for virtual lives. List items of grouped lives carry `virtualLiveGroup` (`id`, `name`, `assetbundleName`, `virtualLiveGroupType`), read from `virtualLiveGroups` once per page; virtual message and solo lives have no banner of their own, and the group's `assetbundleName` names theirs.

Virtual Live details expand reward resource boxes by ID and purpose from the same region, with no cross-region fallback: `virtualLiveRewards` with `virtual_live_reward`, and for solo lives (`virtualLiveType: solo_virtual_live`, JP 7.0.0 and later) `virtualLiveTotalCheerPointRewards` with `virtual_live_total_cheer_point_reward` and `virtualLiveTotalCheerPointSurplusReward` with `virtual_live_total_cheer_point_surplus_reward`. All boxes are read in one composite-key read and the items their details name with one `GetByIDs` per entity. A solo live's `virtualLiveVirtualItemOverrideCost`, the item its cheer items cost instead of virtual coins and crystals, adds `costResourceName` (and `costResourceAssetbundleName` for item types whose icon needs it).

Gacha list requests support the optional `ongoing` boolean. When `ongoing=true`, records are filtered to `startAt <= now <= endAt` before sorting and pagination; omitted or `false` preserves the existing list behavior. `card_id` takes comma-separated numeric card IDs (`400 INVALID_REQUEST` otherwise) and keeps the gachas whose pool (`gachaDetails`) or pick-ups (`gachaPickups`) hold any of them; it reads the record keys of the `gachaDetails.cardId` and `gachaPickups.cardId` indexes and the gachas list projection, never the gachas themselves. A card detail's `gachas` stays limited to pick-ups, each with `id`, `name`, `assetbundleName`, `startAt`, and `endAt`; its event entries' `event` summaries also carry `virtualLiveId` and `unit` (the event story's main unit, else the event's own `unit`, as the event list reports it).

Event honor bonuses are returned as a typed `items` envelope filtered to the requested event and sorted by ascending `id`. Each item exposes only `id`, `eventId`, `honorId`, `leaderGameCharacterId`, and `bonusRate`, with same-region lightweight `honor`, `honor.group`, and `leaderGameCharacterUnit` associations when present. This endpoint accepts no query parameters.

### Store Read Errors

A public `GET` answers `200` only when every store read its answer needs
succeeded. A failed read, including one cut short by a cancelled request,
returns the endpoint's query error (`500`, for example `EVENT_QUERY_ERROR`,
`CARD_QUERY_ERROR`, `VIRTUAL_LIVE_QUERY_ERROR`), never a `200` with a field or
item silently missing: the response cache and the edge cache would keep such
an answer. A related record that does not exist keeps its documented
treatment (the field is `null` or omitted, the item skipped). This covers the
enrichment reads too: release conditions, event units, banner characters and
virtual lives, deck bonus characters, the current-event flag, ranking and
virtual live reward boxes with their titles and items, every part of the card
detail and card events, virtual live groups, vocals, pamphlets and tickets,
and Character2D display names. `GET /api/v1/versions` answers
`500 VERSION_QUERY_ERROR` when any configured region's version cannot be read,
instead of leaving the region out; a region without a stored or complete
version is still left out.

## Caching Headers

With `EDGE_CACHE_ENABLED=true` (default `false`), responses carry headers that
let Cloudflare and browsers cache successful public `GET` answers. With it
off, none of the headers below are sent. Response bodies are the same either
way.

Cloudflare does not cache JSON by default: the host needs a Cache Rule that
makes these routes eligible for cache and respects the origin's cache headers.
Every answer the rule may match carries explicit headers, so nothing falls back
to Cloudflare's default TTLs.

Every public `GET` route is classified in `edgeCacheRoutes`
(`internal/transport/http/public_routes.go`);
`TestEdgeCacheRoutesClassifyEveryPublicGETRoute` fails for a route that is not.

The tier lifetimes depend on `EDGE_CACHE_PURGE_ENABLED` (default `false`),
which selects them in every role that serves public routes: with it on, the
role that owns the sync purges the edge after each sync (see "Purging" below),
so answers can stay fresh much longer. Without the purge the edge only learns
of new data when an answer expires, so the short lifetimes stay.

| Tier | Routes | Without purge: `max-age` / `stale-while-revalidate` | With purge: `max-age` / `stale-while-revalidate` |
|---|---|---|---|
| live | `versions`, `events`, `gachas`, `virtualLives`, `game-news`, `musics/:region/list`, `search`, and every `*/regions/:id/availability` route | 60 s / 3600 s | 86400 s (1 day) / 2592000 s (30 days) |
| catalogue | every other data route | 300 s / 604800 s (7 days) | 604800 s (7 days) / 2592000 s (30 days) |
| never | `health` (this pod's state), `build-info` (the serving build) | — | — |

A `200` answer of a live or catalogue route gets:

- `Cache-Control: public, max-age=0`: browsers revalidate every time.
- `Cloudflare-CDN-Cache-Control: max-age=<fresh>, stale-while-revalidate=<stale>`,
  the tier's values bounded by the moment the handler reported through
  `cachehint.ValidUntil` (a spoiler reveal, the current event's end or the
  next event's start, a gacha or game-news item starting or ending):
  `max-age` is at most the whole seconds left, and `max-age` plus
  `stale-while-revalidate` never passes that moment. With less than one
  second left the answer gets `Cache-Control: private, no-store` instead. The
  seconds left are measured with the serving pod's clock. A response cache
  hit carries the moment stored with the entry, so it is bounded the same way
  although the handler does not run.
- `ETag`: a weak tag over the content type and the body bytes. A matching
  `If-None-Match` gets `304 Not Modified` with the same cache headers and no
  body. The handler (or the response cache) still runs, so a time-dependent
  answer is never kept alive by a tag; the 304 saves the bytes. Bodies over
  4 MiB stream through without an `ETag`.
- `Cache-Tag`: always `master-data`; `region-all` for region-less routes and
  for cross-region routes; `region-<region>` for routes with a `:region`
  parameter whose lower-cased value is a configured region (any other value
  is never written into the header). Cloudflare strips the header before the
  client. Tags are lower-case; Cloudflare matches them case-insensitively.

Cross-region routes answer from other regions' data or sync state, and are
marked `AcrossRegions` in the table: every availability route, `/versions`,
`musics/:region/list` (`availableRegions`, and JP decides `regionLimited`),
`events/:region/:id/detail` (`availableRegions` on the event and its musics,
and reward boxes that fall back to JP), `events/:region/:id/musics`
(`availableRegions`), `events/:region/:id/rewards` (reward boxes that fall
back to JP), and `search/:region` (names in every region, and music items'
`availableRegions`). They are in the live tier. Every purge after a sync includes
`region-all`, so another region's sync refreshes them too; without the purge
they can lag by up to 60 s, plus one stale answer while the edge revalidates.

Every other answer gets `Cache-Control: private, no-store`: any status but
`200` of a classified route, a region that is not ready, a never route, and
every answer outside the classified `GET` routes (admin, internal, docs,
probes, the startup gate's `503`, unmatched routes' `404`). A handler that sets
its own `Cache-Control` (the admin UI and its event stream) keeps it; none of
them is public.

CORS, under the same switch: every answer of a classified `GET` route carries
`Access-Control-Allow-Origin: *`, without credentials and without
`Vary: Origin`. The wildcard, not the request's `Origin`, is sent because an
edge-cached answer is served to every origin. Only simple cross-origin `GET`
requests are supported: `OPTIONS` is not answered (it returns `404`), so a
request that needs a preflight (custom headers, other methods) fails. No other
route carries CORS headers.

### Purging

With `EDGE_CACHE_PURGE_ENABLED=true`, the role that owns the sync lifecycle
(`standalone` or `control`, never `serve`) purges Cloudflare's cache by tag
(`POST /client/v4/zones/<zone>/purge_cache`). With long lifetimes a missed
purge is days of stale answers and an extra purge is one cheap request, so it
purges whenever a region's answers may have changed:

- after every region run that got as far as saving its `running` status,
  whatever the outcome. A run that reached the store write (success, a
  failure after the write started, where two commits may be mixed, or a
  `success` status that could not be saved) purges the region's tags. A run
  that stopped before writing (a load failure, or the rate-limit fallback,
  which only re-saves the previous `success` status) purges only
  `region-all`: its sync state changed (`success` → `failed` changes
  availability answers), but the region's stored data and its edge copies
  are still correct;
- after a skip (commit or versions manifest unchanged) that rebuilt derived
  data (relation indexes, list projections);
- after a skip when the region's latest status before the run was not
  `success`, since that earlier run may have rewritten the store without its
  purge being sent;
- once when the process starts: `master-data` and the extra tags, covering a
  purge lost with the previous process (killed before it was sent, dropped at
  shutdown) and a rollout of the control role;
- once more for the same tags, no earlier than 60 s after the tag's latest
  purge, for every purge above except the startup one: an answer a serve pod
  computed from the old data and returned after the first purge would
  otherwise stay at the edge. A follow-up goes out only when due, merged with
  whatever else is ready then.

A region purge sends `region-<region>`, `region-all`, and every tag in
`EDGE_CACHE_PURGE_EXTRA_TAGS`; a purge for a run that wrote nothing sends
`region-all` only, so the region's own answers and what the extra tags name
stay at the edge. Only a skip after a `success` latest status
that rebuilt nothing sends no purge.

- Purges run in the background and never block or fail the sync.
- Tags that arrive within 10 s of the first are merged, de-duplicated, into
  one request (at most 100 tags; more are split), together with any requeued
  tags and follow-ups that are due.
- Every request, retries and manual purges included, waits for a slot at
  least 15 s after the previous one, so one process sends at most 4 requests
  a minute (Cloudflare's free plan allows 5 per account). The limit is per
  process: a manual purge on another pod is not counted.
- A network error, `429`, `5xx`, or a `200` whose body has `"success": false`
  is retried, up to 4 attempts in all, after 2 s, 4 s, then 8 s (at most
  60 s), or after `Retry-After` when that is longer. Another `4xx` is not
  retried. A background purge whose attempts all fail (or that runs past 3
  minutes) is kept and tried again every 5 minutes until it succeeds, even
  when it can never succeed (a `403` from a token without the Cache Purge
  permission keeps requeueing, with an error log each time, until the token
  is fixed); see the runbook for the alert. Tags that arrive meanwhile still
  go out after their own 10 s window. The pending tags are a set, so memory
  stays bounded.
- `sekai_edge_cache_purge_attempts_total{trigger,outcome}` counts attempts:
  `trigger` is `background` or `manual`; `outcome` is `success`, `retry`
  (failed and retried), or `failed` (given up for now: requeued, dropped at
  shutdown, or answered to the admin). A failed purge is also logged as
  `edge cache purge failed`. The API token is never logged.
- On shutdown, once the sync workers have stopped, everything pending is sent
  at once with a fresh context that ends at the shutdown deadline
  (`SHUTDOWN_TIMEOUT_SECONDS`) or after 10 s, whichever is first; with no time
  left it is dropped at once. Follow-ups not yet due are dropped. A flush
  right after another purge waits for the 15 s request slot, longer than the
  10 s grace, so it is usually dropped. What is not sent is counted as
  `failed` when a send was cut short; the purge at the next start covers
  everything dropped.

An admin can purge by hand with
`POST /api/v1/admin/master-data/edge-cache/purge` (see "Admin Endpoints").

`EDGE_CACHE_PURGE_ENABLED` must be set on the serving roles and on the role
that owns the sync alike: long lifetimes without the purge keep old answers
at the edge for up to 7 days. The startup purge runs in the control process
only, possibly before the serve pods have rolled, so a rollout that changes
response bodies needs a manual purge of `master-data` once every serve pod
runs the new build. Enable and disable order, and the rollout step, are in
[release.md](release.md#edge-cache-purge).

## Response Time Header

Every answer of a route or of the not-found handler carries
`X-Response-Time` (the router's own trailing-slash redirects do not, like
`X-Request-ID`), the time the server took in milliseconds with a unit suffix, for example `X-Response-Time: 12.345ms`. It
runs from the arrival of the request to the moment the response headers are
sent: the whole handler time for the public `GET` routes, the time to the first
byte for a streamed answer. It excludes the network, so it is the number to
compare routes by. An answer served from an edge cache repeats the value from
the request that filled the cache.

Headers this API defines itself are named with an `X-` prefix
(`X-Response-Time`, `X-Request-ID`, `X-Cache`). Names fixed by a standard or by
the CDN (`ETag`, `Cache-Control`, `Cloudflare-CDN-Cache-Control`, `Cache-Tag`,
`Access-Control-Allow-Origin`) keep their names.

## Admin Endpoints

Bearer token from the configured OIDC provider is required.

- `GET /api/v1/admin/profile`
- `GET /api/v1/admin/master-data/events`
- `GET /api/v1/admin/master-data/status`
- `POST /api/v1/admin/master-data/sync`
- `POST /api/v1/admin/master-data/sync/force`
- `POST /api/v1/admin/master-data/edge-cache/purge`: purges the Cloudflare
  edge cache by tag. The optional body `{"regions": ["jp"]}` purges
  `region-<region>` for each region and `region-all`; an empty body or no
  regions purges `master-data` (every answer of this API). Both add
  `EDGE_CACHE_PURGE_EXTRA_TAGS`. It answers `{"status":"ok","tags":[...]}`
  with the purged tags, `400 INVALID_REQUEST` for a region that is not
  configured, `503 EDGE_CACHE_PURGE_DISABLED` when purging is not configured
  in this role, and `502 EDGE_CACHE_PURGE_FAILED` when Cloudflare still
  refuses after the retries (a manual purge is not requeued). The body is at
  most 4 KiB and 32 regions; an empty body, chunked or not, means no regions.
  It shares the rate limit above, so it can take up to 45 s.

The SSE endpoint `GET /api/v1/admin/master-data/events` is under the admin path and remains authentication-protected. The dashboard SSE connection may pass `access_token` as a query parameter.

Sync endpoints accept optional JSON:

```json
{ "region": "jp" }
```

Use an empty payload for all configured regions.

## Internal Endpoints

- `POST /api/v1/internal/github/webhooks/master-data`

This endpoint requires `MASTER_DATA_GITHUB_WEBHOOK_SECRET` and a valid `X-Hub-Signature-256` header. It matches configured GitHub source `owner`, `repo`, and `ref`, and only push events with changed `versions.json` trigger sync.
