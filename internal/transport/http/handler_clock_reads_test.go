package http

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// reviewedClockReads lists every handler function that reads the clock
// (time.Now, time.Since, time.Until), keyed "file:function", with the reason
// its answer stays correct under the response cache and the edge cache
// headers. A public read whose answer depends on the clock must report the
// next moment it changes through cachehint.ValidUntil; otherwise a cache keeps
// the old answer past that moment.
//
// TestHandlerClockReadsAreReviewed fails for a clock read that is not listed
// here, so a new one is reviewed before it ships, and for a stale entry.
var reviewedClockReads = map[string]string{
	"admin/admin_login_handler.go:(*AdminLoginHandler).Callback":                       "admin login; not a public read, never cached",
	"cards/card_handler.go:(*CardHandler).List":                                        "spoiler filter reports through shared.FilterSpoilerItemsContext",
	"events/event_handler.go:(*EventHandler).Current":                                  "reports CurrentEventUntil's moment",
	"events/event_handler.go:(*EventHandler).listAllEvents":                            "spoiler filter reports through shared.FilterSpoilerItemsContext",
	"events/event_handler.go:(*EventHandler).isCurrentEvent":                           "reports CurrentEventUntil's moment",
	"gachas/gacha_handler.go:(*GachaHandler).List":                                     "spoiler filter and filterOngoingGachas report",
	"gamenews/game_news_handler.go:(*GameNewsHandler).List":                            "filterCurrentGameNews reports",
	"lookups/costume3d_outfit_handler.go:(*LookupHandler).loadCostume3DOutfits":        "reports groupCostume3DOutfits' first reveal",
	"lookups/lookup_handler.go:(*LookupHandler).list":                                  "spoiler filter reports through shared.FilterSpoilerItemsContext",
	"lookups/mysekai_music_record_handler.go:(*LookupHandler).loadMysekaiMusicRecords": "spoiler filter reports through shared.FilterSpoilerItemsContext",
	"lookups/stamp_handler.go:(*LookupHandler).loadStampItems":                         "reports the first hidden stamp's reveal",
	"musics/music_handler.go:(*MusicHandler).List":                                     "spoiler filter reports through shared.FilterSpoilerItemsContext",
	"musics/music_handler.go:(*MusicHandler).buildMusicVocalsByMusicID":                "filterPublishedMusicVocals reports",
	"musics/music_handler.go:(*MusicHandler).loadMusicVocalCharacterIDs":               "filterPublishedMusicVocals reports",
	"shared/published_page.go:PublishedRecordsPage":                                    "spoiler filter reports through shared.FilterSpoilerItemsContext",
	"search/search_handler.go:(*SearchHandler).searchKind":                             "spoiler filter reports through shared.FilterSpoilerItemsContext",
	"search/search_handler.go:(*SearchHandler).searchRefined":                          "spoiler filter reports through shared.FilterSpoilerItemsContext",
	"system/github_webhook_handler.go:(*GitHubWebhookHandler).MasterData":              "webhook POST retry-after; not a public read, never cached",
	"virtuallives/virtual_live_handler.go:(*VirtualLiveHandler).List":                  "spoiler filter reports through shared.FilterSpoilerItemsContext",
}

func TestHandlerClockReadsAreReviewed(t *testing.T) {
	found, err := handlerClockReads("handlers")
	if err != nil {
		t.Fatal(err)
	}

	keys := make([]string, 0, len(found))
	for key := range found {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if strings.TrimSpace(reviewedClockReads[key]) == "" {
			t.Errorf("%s reads the clock but is not in reviewedClockReads; report the next change through cachehint.ValidUntil and list it with a reason", key)
		}
	}
	for key := range reviewedClockReads {
		if !found[key] {
			t.Errorf("reviewedClockReads lists %s, which no longer reads the clock", key)
		}
	}
}

// handlerClockReads returns the "file:function" keys of the non-test
// functions under root that read the clock.
func handlerClockReads(root string) (map[string]bool, error) {
	found := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		timeName := timeImportName(file)
		if timeName == "" {
			return nil
		}
		relative, _ := filepath.Rel(root, path)
		for _, decl := range file.Decls {
			if function, ok := decl.(*ast.FuncDecl); ok && readsClock(function, timeName) {
				found[filepath.ToSlash(relative)+":"+functionName(function)] = true
			}
		}
		return nil
	})
	return found, err
}

// timeImportName is the name file uses for the time package, or "" when it
// does not import it.
func timeImportName(file *ast.File) string {
	for _, spec := range file.Imports {
		if importPath, _ := strconv.Unquote(spec.Path.Value); importPath != "time" {
			continue
		}
		if spec.Name != nil {
			return spec.Name.Name
		}
		return "time"
	}
	return ""
}

// readsClock reports whether function's body uses time.Now, time.Since or
// time.Until, with timeName the file's name for the time package.
func readsClock(function *ast.FuncDecl, timeName string) bool {
	if function.Body == nil {
		return false
	}
	reads := false
	ast.Inspect(function.Body, func(node ast.Node) bool {
		selector, ok := node.(*ast.SelectorExpr)
		if !ok {
			return !reads
		}
		if pkg, ok := selector.X.(*ast.Ident); ok && pkg.Name == timeName {
			switch selector.Sel.Name {
			case "Now", "Since", "Until":
				reads = true
			}
		}
		return !reads
	})
	return reads
}

func functionName(function *ast.FuncDecl) string {
	if function.Recv == nil || len(function.Recv.List) == 0 {
		return function.Name.Name
	}
	receiver := function.Recv.List[0].Type
	prefix := ""
	if star, ok := receiver.(*ast.StarExpr); ok {
		receiver, prefix = star.X, "*"
	}
	if ident, ok := receiver.(*ast.Ident); ok {
		return "(" + prefix + ident.Name + ")." + function.Name.Name
	}
	return function.Name.Name
}
