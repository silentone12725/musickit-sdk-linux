// Package pages turns Apple's catalog, editorial and library responses into
// ready-made UI pages, assembled the way the web player assembles its own: Home
// (Listen Now), New and Radio (editorial groupings), Search (results,
// suggestions and the landing page), the charts, detail pages and the user's
// library and history.
//
// Every function is pure: it takes a response decoded with Decode and returns a
// Page. The shelf kinds are the ones the web player draws (display.kind of a
// personal recommendation, the numeric editorialElementKind of the editorial
// tree). A kind this package does not know is left out, as the web player does.
package pages

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Artwork is a picture: the URL holds {w} and {h} for the size wanted.
type Artwork struct {
	URL     string `json:"url"`
	Width   int64  `json:"width"`
	Height  int64  `json:"height"`
	BgColor string `json:"bgColor,omitempty"`
}

// Item is one thing in a section: an album, song, playlist, artist, station,
// video, curator or editorial item.
type Item struct {
	ID string `json:"id"`
	// Kind is Apple's resource type: albums, songs, library-albums, ...
	Kind     string   `json:"kind"`
	Name     string   `json:"name"`
	Subtitle string   `json:"subtitle,omitempty"`
	Artwork  *Artwork `json:"artwork,omitempty"`
	// Badge is the small caps line above a card ("NEW ALBUM").
	Badge       string `json:"badge,omitempty"`
	Description string `json:"description,omitempty"`
	// TallArtwork is the portrait picture of "Top Picks" style shelves.
	TallArtwork *Artwork `json:"tallArtwork,omitempty"`
	// Motion, MotionSquare and MotionWide are HLS playlists of the portrait, square and 21:9 loops.
	Motion       string   `json:"motion,omitempty"`
	MotionSquare string   `json:"motionSquare,omitempty"`
	MotionWide   string   `json:"motionWide,omitempty"`
	HeroArtwork  *Artwork `json:"heroArtwork,omitempty"`
	URL          string   `json:"url,omitempty"`
	Explicit     bool     `json:"explicit"`
	DurationMs   *int64   `json:"durationMs,omitempty"`
	// Play is Apple's playParams, as sent.
	Play any `json:"play,omitempty"`
	// CatalogID is, for a library item, the id of its catalog counterpart.
	CatalogID string `json:"catalogId,omitempty"`
	// Detail is the engine route for the item's own data.
	Detail string `json:"detail,omitempty"`
	Album  string `json:"album,omitempty"`
	Genre  string `json:"genre,omitempty"`
	Year   string `json:"year,omitempty"`
	// Track is the disc and track number of a song.
	Track *[2]int64 `json:"track,omitempty"`
}

// SectionKind says how a section is drawn.
type SectionKind string

// The section kinds.
const (
	Hero   SectionKind = "hero"   // a big picture and a headline
	Shelf  SectionKind = "shelf"  // a row to scroll sideways
	Grid   SectionKind = "grid"   // the same items as a grid
	Bricks SectionKind = "bricks" // large named tiles
	List   SectionKind = "list"   // songs, charts
	Links  SectionKind = "links"  // text links
	Banner SectionKind = "banner" // an announcement or a page head
)

// Section is one titled group of items.
type Section struct {
	ID       string      `json:"id"`
	Kind     SectionKind `json:"kind"`
	Title    string      `json:"title,omitempty"`
	Subtitle string      `json:"subtitle,omitempty"`
	// Display is what Apple calls the shelf, or a page head's blurb.
	Display string `json:"display,omitempty"`
	Role    string `json:"role,omitempty"`
	Items   []Item `json:"items"`
	// HasMore says the full contents are a request of their own ("see all").
	HasMore    bool   `json:"hasMore"`
	NextOffset *int64 `json:"nextOffset,omitempty"`
}

// Page is what a UI draws.
type Page struct {
	Kind       string    `json:"kind"`
	Title      string    `json:"title"`
	Sections   []Section `json:"sections"`
	NextOffset *int64    `json:"nextOffset,omitempty"`
	Total      *int64    `json:"total,omitempty"`
}

// SuggestedTerm is one text suggestion.
type SuggestedTerm struct {
	Term    string `json:"term"`
	Display string `json:"display"`
}

// SearchSuggestions is the answer to a term being typed.
type SearchSuggestions struct {
	Terms []SuggestedTerm `json:"terms"`
	Top   []Item          `json:"top"`
}

// Decode parses an Apple response for the functions of this package. Numbers
// are kept as sent.
func Decode(b []byte) (any, error) {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		return nil, err
	}
	return v, nil
}

// New returns a page of the given sections.
func New(kind, title string, sections ...Section) Page {
	if sections == nil {
		sections = []Section{}
	}
	return Page{Kind: kind, Title: title, Sections: sections}
}

// ── reading Apple's JSON ────────────────────────────────────────────────────

// at walks a path of object keys (string) and array indexes (int); nil when absent.
func at(v any, path ...any) any {
	for _, p := range path {
		switch k := p.(type) {
		case string:
			m, _ := v.(map[string]any)
			v = m[k]
		case int:
			a, _ := v.([]any)
			if k >= len(a) {
				return nil
			}
			v = a[k]
		}
	}
	return v
}

// str is the string at path, "" when absent.
func str(v any, path ...any) string {
	s, _ := at(v, path...).(string)
	return s
}

func arr(v any, path ...any) []any {
	a, _ := at(v, path...).([]any)
	return a
}

func integer(v any, path ...any) (int64, bool) {
	n, ok := at(v, path...).(json.Number)
	if !ok {
		return 0, false
	}
	i, err := n.Int64()
	return i, err == nil
}

func intPtr(v any, path ...any) *int64 {
	if i, ok := integer(v, path...); ok {
		return &i
	}
	return nil
}

func first(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// resolve turns an identifier {id, type} into the resource from the response's
// "resources" map; an object that already has attributes is itself.
func resolve(body, v any) any {
	m, _ := v.(map[string]any)
	if _, ok := m["attributes"]; ok {
		return v
	}
	ty, ok1 := m["type"].(string)
	id, ok2 := m["id"].(string)
	if !ok1 || !ok2 {
		return nil
	}
	return at(body, "resources", ty, id)
}

func artwork(v any) *Artwork {
	url := str(v, "url")
	if url == "" {
		return nil
	}
	w, _ := integer(v, "width")
	h, _ := integer(v, "height")
	return &Artwork{URL: url, Width: w, Height: h, BgColor: str(v, "bgColor")}
}

// heroArt are the wide pictures of editorial items, best first.
var heroArt = []string{"subscriptionHero", "superHeroWide", "bannerUber", "storeFlowcase", "staticDetailTall", "backgroundStatic1x1"}

func editorialArt(attrs any, keys ...string) *Artwork {
	for _, k := range keys {
		if a := artwork(at(attrs, "editorialArtwork", k)); a != nil {
			return a
		}
	}
	return nil
}

func video(attrs any, keys ...string) string {
	for _, k := range keys {
		if s := str(attrs, "editorialVideo", k, "video"); s != "" {
			return s
		}
	}
	return ""
}

func detailRoute(kind, id string) string {
	switch kind {
	case "albums", "playlists", "artists":
		return "/api/v1/catalog/" + kind + "/" + id
	case "genres":
		return "/api/v1/pages/charts?genre=" + id
	}
	return ""
}

func genreOf(attrs any) string {
	for _, g := range arr(attrs, "genreNames") {
		if s, ok := g.(string); ok && s != "Music" {
			return s
		}
	}
	return ""
}

func yearOf(attrs any) string {
	r := []rune(str(attrs, "releaseDate"))
	return string(r[:min(len(r), 4)])
}

// item builds an item from a resource; false when it has no name.
func item(res any) (Item, bool) {
	attrs := at(res, "attributes")
	kind, ok1 := at(res, "type").(string)
	id, ok2 := at(res, "id").(string)
	if attrs == nil || !ok1 || !ok2 {
		return Item{}, false
	}
	name := ""
	for _, p := range [][]any{
		{"name"}, {"title", "stringForDisplay"}, {"designTag"},
		// A promo card carries its name only in the plain notes; the search
		// landing's editorial items only in the notes.
		{"plainEditorialNotes", "name"}, {"editorialNotes", "name"},
	} {
		if name = str(attrs, p...); name != "" {
			break
		}
	}
	if name == "" {
		return Item{}, false
	}
	it := Item{
		ID:           id,
		Kind:         kind,
		Name:         name,
		Subtitle:     first(str(attrs, "artistName"), first(str(attrs, "curatorName"), first(str(attrs, "plainEditorialNotes", "short"), str(attrs, "description", "short")))),
		Description:  stripTags(first(str(attrs, "plainEditorialNotes", "short"), str(attrs, "editorialNotes", "short"))),
		HeroArtwork:  editorialArt(attrs, heroArt...),
		TallArtwork:  editorialArt(attrs, "superHeroTall", "staticDetailTall", "subscriptionCover"),
		Motion:       video(attrs, "motionTallVideo3x4", "motionDetailTall"),
		MotionSquare: video(attrs, "motionSquareVideo1x1", "motionDetailSquare"),
		MotionWide:   video(attrs, "motionWideVideo21x9", "motionArtistWide16x9", "motionArtistFullscreen16x9"),
		CatalogID:    first(str(res, "relationships", "catalog", "data", 0, "id"), str(attrs, "playParams", "catalogId")),
		Album:        str(attrs, "albumName"),
		Genre:        genreOf(attrs),
		Year:         yearOf(attrs),
		Explicit:     str(attrs, "contentRating") == "explicit",
		DurationMs:   intPtr(attrs, "durationInMillis"),
		Play:         at(attrs, "playParams"),
		URL:          str(attrs, "url"),
		Artwork:      artwork(at(attrs, "artwork")),
	}
	if !strings.HasPrefix(kind, "library-") {
		it.Detail = detailRoute(kind, id)
	}
	if n, ok := integer(attrs, "trackNumber"); ok {
		disc, ok := integer(attrs, "discNumber")
		if !ok {
			disc = 1
		}
		it.Track = &[2]int64{disc, n}
	}
	// Library artists carry no picture of their own: use the catalog artist's.
	if it.Artwork == nil {
		it.Artwork = artwork(at(res, "relationships", "catalog", "data", 0, "attributes", "artwork"))
	}
	return it, true
}

// inline builds the items of resources that already carry their attributes.
func inline(data []any) []Item {
	out := []Item{}
	for _, r := range data {
		if it, ok := item(r); ok {
			out = append(out, it)
		}
	}
	return out
}

// itemsOf builds the items of identifiers, resolved against body.
func itemsOf(body any, ids []any) []Item {
	out := []Item{}
	for _, v := range ids {
		if it, ok := item(resolve(body, v)); ok {
			out = append(out, it)
		}
	}
	return out
}

// OffsetOfNext is the offset of an Apple "next" link, nil when it has none.
func OffsetOfNext(next string) *int64 {
	_, q, ok := strings.Cut(next, "?")
	if !ok {
		return nil
	}
	for _, kv := range strings.Split(q, "&") {
		if v, ok := strings.CutPrefix(kv, "offset="); ok {
			if n, err := strconv.ParseInt(v, 10, 64); err == nil {
				return &n
			}
			return nil
		}
	}
	return nil
}

func section(id string, kind SectionKind, title string, items []Item) Section {
	if items == nil {
		items = []Item{}
	}
	return Section{ID: id, Kind: kind, Title: title, Items: items}
}

// ── Home (Listen Now) and the search landing ────────────────────────────────

// recommendationKind is the shelf a recommendation is drawn as, "" for one the
// web player does not draw.
func recommendationKind(display string) SectionKind {
	switch display {
	case "MusicSuperHeroShelf", "MusicNotesHeroShelf":
		return Hero
	case "MusicCoverShelf", "MusicCardShelf", "MusicCircleCoverShelf":
		return Shelf
	case "MusicCoverGrid", "MusicHorizontalLockupGrid", "MusicCircleCoverGrid":
		return Grid
	case "MusicNamedBrickShelf":
		return Bricks
	}
	return ""
}

// maxNest is how deep a recommendation may nest recommendations.
const maxNest = 4

// recommendationTitle is the recommendation's own title, else the lead-in plus
// the name of its primary content, else its reason.
func recommendationTitle(rec any) string {
	if t := str(rec, "attributes", "title", "stringForDisplay"); t != "" {
		return t
	}
	if prefix := str(rec, "attributes", "titleWithoutName", "stringForDisplay"); prefix != "" {
		n := str(rec, "relationships", "primary-content", "data", 0, "attributes", "name")
		if n != "" && !strings.Contains(strings.ToLower(prefix), strings.ToLower(n)) {
			return prefix + " " + n
		}
		return prefix
	}
	return str(rec, "attributes", "reason", "stringForDisplay")
}

// recommendationItems collects what a recommendation holds, flattening the
// recommendations nested in it.
func recommendationItems(body, rec any, depth int, short bool, out *[]Item) {
	if depth > maxNest {
		return
	}
	for _, raw := range arr(rec, "relationships", "contents", "data") {
		entry := resolve(body, raw)
		if entry == nil {
			entry = raw
		}
		if str(entry, "type") == "personal-recommendation" {
			recommendationItems(body, entry, depth+1, short, out)
		} else if it, ok := item(entry); ok {
			// A category brick carries the short name, as the web player draws it.
			if n := str(entry, "attributes", "shortName"); short && n != "" {
				it.Name = n
			}
			it.Badge = first(str(raw, "meta", "reason", "stringForDisplay"), str(entry, "meta", "reason", "stringForDisplay"))
			*out = append(*out, it)
		}
	}
	for _, child := range arr(rec, "relationships", "recommendations", "data") {
		if r := resolve(body, child); r != nil {
			child = r
		}
		recommendationItems(body, child, depth+1, short, out)
	}
}

func dedupe(items []Item) []Item {
	seen := map[[2]string]bool{}
	return slices.DeleteFunc(items, func(i Item) bool {
		k := [2]string{i.Kind, i.ID}
		had := seen[k]
		seen[k] = true
		return had
	})
}

// Recommendations assembles /v1/me/recommendations (Home) and
// /v1/recommendations/{storefront} (the search landing). A recommendation that
// only groups others shows what they hold.
func Recommendations(kind, title string, body any) Page {
	sections := []Section{}
	for _, v := range arr(body, "data") {
		rec := resolve(body, v)
		if rec == nil {
			continue
		}
		id := str(rec, "id")
		if slices.ContainsFunc(sections, func(s Section) bool { return s.ID == id }) {
			continue
		}
		switch str(rec, "type") {
		case "personal-recommendation":
			display := str(rec, "attributes", "display", "kind")
			sk := recommendationKind(display)
			if sk == "" {
				continue
			}
			var items []Item
			recommendationItems(body, rec, 0, sk == Bricks, &items)
			items = dedupe(items)
			if len(items) == 0 {
				continue
			}
			s := section(id, sk, recommendationTitle(rec), items)
			s.Display = display
			s.Role = str(rec, "attributes", "kind")
			s.HasMore, _ = at(rec, "attributes", "hasSeeAll").(bool)
			sections = append(sections, s)
		case "marketing-items":
			if t := str(rec, "attributes", "title"); t != "" {
				s := section(id, Banner, t, nil)
				s.Subtitle = str(rec, "attributes", "subtitle")
				sections = append(sections, s)
			}
		}
	}
	return New(kind, title, sections...)
}

// SeeAll assembles the full contents of one recommendation.
func SeeAll(body any) Page {
	p := Recommendations("home.seeAll", "", body)
	if len(p.Sections) > 0 {
		p.Title = p.Sections[0].Title
	}
	return p
}

// ── New and Radio (editorial groupings) ─────────────────────────────────────

// editorialKind is the section an editorial element kind is drawn as.
func editorialKind(code string) SectionKind {
	switch code {
	case "316", "317", "320", "383":
		return Hero
	case "326", "327", "345", "385", "387", "488":
		return Shelf
	case "386", "394":
		return Bricks
	case "391":
		return Links
	}
	return ""
}

// heroCard is a hero element: designBadge over designTag, with its own picture.
func heroCard(el any) (Item, bool) {
	attrs := at(el, "attributes")
	name := str(attrs, "designTag")
	art := artwork(at(attrs, "artwork"))
	if art == nil {
		art = artwork(at(attrs, "editorialArtwork", "subscriptionHero"))
	}
	id, ok := at(el, "id").(string)
	if name == "" || art == nil || !ok || id == "" {
		return Item{}, false
	}
	return Item{
		ID: id, Kind: "editorial-elements", Name: name, Artwork: art,
		Badge: str(attrs, "designBadge"),
		URL:   first(str(attrs, "link", "url"), contentsURL(el)),
	}, true
}

// contentsURL is the web address of the first thing a hero element holds, for
// one with no link of its own.
func contentsURL(el any) string {
	c := at(el, "relationships", "contents", "data", 0)
	dir := map[string]string{
		"albums": "album", "playlists": "playlist", "stations": "station",
		"artists": "artist", "music-videos": "music-video",
	}[str(c, "type")]
	id := str(c, "id")
	if dir == "" || id == "" {
		return ""
	}
	return "https://music.apple.com/us/" + dir + "/x/" + id
}

func isDigits(s string) bool {
	return strings.Trim(s, "0123456789") == ""
}

// Browse assembles /v1/editorial/{sf}/groupings: the grouping holds a tab, the
// tab holds sections, each section holds its contents directly or through one
// more level of elements.
func Browse(title string, body any) Page {
	tab := at(body, "data", 0, "relationships", "tabs", "data", 0)
	sections := []Section{}
	for _, el := range arr(tab, "relationships", "children", "data") {
		code := str(el, "attributes", "editorialElementKind")
		sk := editorialKind(code)
		if sk == "" {
			continue
		}
		items := itemsOf(body, arr(el, "relationships", "contents", "data"))
		for _, child := range arr(el, "relationships", "children", "data") {
			if card, ok := heroCard(child); ok {
				items = append(items, card)
				continue
			}
			badge := str(child, "attributes", "designBadge")
			for _, it := range itemsOf(body, arr(child, "relationships", "contents", "data")) {
				it.Badge = badge
				items = append(items, it)
			}
		}
		// "More to Explore": plain labelled links, no contents.
		if code == "391" {
			for _, l := range arr(el, "attributes", "links") {
				label, url := str(l, "label"), str(l, "url")
				if label != "" && url != "" {
					items = append(items, Item{ID: label, Kind: "links", Name: label, URL: url})
				}
			}
		}
		if len(items) == 0 {
			continue
		}
		s := section(str(el, "id"), sk, str(el, "attributes", "name"), items)
		s.Display = code
		// The shelf's own element is a room whose contents are the full list.
		s.HasMore = (code == "326" || code == "327") && s.Title != "" && isDigits(s.ID)
		sections = append(sections, s)
	}
	return New("new", title, sections...)
}

// ── Charts and genres ───────────────────────────────────────────────────────

// Charts assembles /v1/catalog/{sf}/charts: one section per chart.
func Charts(title string, body any) Page {
	sections := []Section{}
	for _, ty := range []string{"songs", "albums", "playlists", "music-videos"} {
		for _, chart := range arr(body, "results", ty) {
			items := inline(arr(chart, "data"))
			if len(items) == 0 {
				continue
			}
			kind := Shelf
			if ty == "songs" {
				kind = List
			}
			s := section(ty+":"+first(str(chart, "chart"), "chart"), kind, str(chart, "name"), items)
			s.Role = str(chart, "chart")
			s.NextOffset = OffsetOfNext(str(chart, "next"))
			sections = append(sections, s)
		}
	}
	return New("charts", title, sections...)
}

// Genres assembles /v1/catalog/{sf}/genres: the children of Apple's "Music"
// genre (34) when listed, else every genre without a parent.
func Genres(title string, body any) Page {
	var kids, roots []any
	for _, g := range arr(body, "data") {
		switch parent := str(g, "attributes", "parentId"); {
		case parent == "34":
			kids = append(kids, g)
		case parent == "" && str(g, "id") != "34":
			roots = append(roots, g)
		}
	}
	if len(kids) == 0 {
		kids = roots
	}
	if items := inline(kids); len(items) > 0 {
		return New("genres", title, section("genres", Bricks, "", items))
	}
	return New("genres", title)
}

// ── Search ──────────────────────────────────────────────────────────────────

var searchTitles = map[string]string{
	"top": "Top Results", "topResults": "Top Results", "songs": "Songs", "albums": "Albums",
	"artists": "Artists", "playlists": "Playlists", "music-videos": "Music Videos",
	"stations": "Stations", "apple-curators": "Curators", "curators": "Curators",
	"record-labels": "Record Labels", "library-songs": "Songs", "library-albums": "Albums",
	"library-artists": "Artists", "library-playlists": "Playlists",
	"library-music-videos": "Music Videos",
}

// Search assembles catalog or library search results: a section per resource
// type, in the order Apple reports, then any type it did not list.
func Search(kind, term string, body any) Page {
	results, _ := at(body, "results").(map[string]any)
	var order []string
	for _, v := range arr(body, "meta", "results", "order") {
		if s, ok := v.(string); ok {
			order = append(order, s)
		}
	}
	var rest []string
	for k := range results {
		if !slices.Contains(order, k) {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	sections := []Section{}
	for _, ty := range append(order, rest...) {
		group, ok := results[ty]
		if !ok {
			continue
		}
		items := inline(arr(group, "data"))
		if len(items) == 0 {
			continue
		}
		k := Shelf
		if strings.HasSuffix(ty, "songs") || ty == "topResults" {
			k = List
		}
		s := section(ty, k, first(searchTitles[ty], ty), items)
		s.NextOffset = OffsetOfNext(str(group, "next"))
		sections = append(sections, s)
	}
	return New(kind, term, sections...)
}

// Suggestions assembles /v1/catalog/{sf}/search/suggestions.
func Suggestions(body any) SearchSuggestions {
	out := SearchSuggestions{Terms: []SuggestedTerm{}, Top: []Item{}}
	for _, s := range arr(body, "results", "suggestions") {
		switch str(s, "kind") {
		case "terms":
			term := str(s, "searchTerm")
			if term != "" && !slices.ContainsFunc(out.Terms, func(h SuggestedTerm) bool { return h.Term == term }) {
				out.Terms = append(out.Terms, SuggestedTerm{Term: term, Display: first(str(s, "displayTerm"), term)})
			}
		case "topResults":
			if hit, ok := item(at(s, "content")); ok &&
				!slices.ContainsFunc(out.Top, func(h Item) bool { return h.ID == hit.ID && h.Kind == hit.Kind }) {
				out.Top = append(out.Top, hit)
			}
		}
	}
	return out
}

// ── Library, history and detail pages ───────────────────────────────────────

// Flat assembles a flat list of library or history resources as one page.
func Flat(kind, title string, shape SectionKind, body any) Page {
	p := New(kind, title)
	p.NextOffset = OffsetOfNext(str(body, "next"))
	p.Total = intPtr(body, "meta", "total")
	if items := itemsOf(body, arr(body, "data")); len(items) > 0 {
		p.Sections = append(p.Sections, section(kind, shape, "", items))
	}
	return p
}

// HistorySection is one titled shelf of a history feed; false when empty.
func HistorySection(id, title string, body any) (Section, bool) {
	items := itemsOf(body, arr(body, "data"))
	return section(id, Shelf, title, items), len(items) > 0
}

func totalMinutes(items []Item) int64 {
	var ms int64
	for _, t := range items {
		if t.DurationMs != nil {
			ms += *t.DurationMs
		}
	}
	return ms / 60_000
}

// Album assembles /v1/catalog/{sf}/albums/{id}?include=tracks: a "head" section
// (the album, its facts in subtitle, its blurb in display) and "tracks".
func Album(body any) Page {
	d := at(body, "data", 0)
	attrs := at(d, "attributes")
	tracks := inline(arr(d, "relationships", "tracks", "data"))
	var facts []string
	for _, f := range []string{genreOf(attrs), yearOf(attrs)} {
		if f != "" {
			facts = append(facts, f)
		}
	}
	if len(tracks) > 0 {
		facts = append(facts, fmt.Sprintf("%d Songs, %d Minutes", len(tracks), totalMinutes(tracks)))
	}
	p := New("album", str(attrs, "name"))
	if head, ok := item(d); ok {
		s := section("head", Banner, "", []Item{head})
		s.Subtitle = strings.Join(facts, " \u2022 ")
		s.Display = stripTags(first(str(attrs, "editorialNotes", "standard"), str(attrs, "editorialNotes", "short")))
		p.Sections = append(p.Sections, s)
	}
	if len(tracks) > 0 {
		p.Sections = append(p.Sections, section("tracks", List, "", tracks))
	}
	return p
}

var months = [12]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}

// Playlist assembles a playlist from its resource (head) and its track list.
func Playlist(head, tracks any) Page {
	d := at(head, "data", 0)
	attrs := at(d, "attributes")
	items := itemsOf(tracks, arr(tracks, "data"))
	name := str(attrs, "name")
	var facts []string
	if when := first(str(attrs, "lastModifiedDate"), str(attrs, "dateAdded")); len(when) >= 7 {
		if m, err := strconv.Atoi(when[5:7]); err == nil && m >= 1 && m <= 12 {
			facts = append(facts, "Last Updated "+months[m-1]+" "+when[:4])
		}
	}
	facts = append(facts, fmt.Sprintf("%d Songs, %d minutes", len(items), totalMinutes(items)))
	p := New("playlist", name)
	if h, ok := item(d); ok {
		s := section("head", Banner, "", []Item{h})
		s.Subtitle = strings.Join(facts, " \u2022 ")
		s.Display = str(attrs, "description", "standard")
		p.Sections = append(p.Sections, s)
	}
	if len(items) > 0 {
		p.Sections = append(p.Sections, section("tracks", List, "", items))
	}
	return p
}

// Artist assembles /v1/catalog/{sf}/artists/{id}?views=...: a "head" section
// and the shelves of the artist's views.
func Artist(body any) Page {
	d := at(body, "data", 0)
	p := New("artist", str(d, "attributes", "name"))
	if head, ok := item(d); ok {
		if head.HeroArtwork == nil {
			head.HeroArtwork = head.Artwork
		}
		p.Sections = append(p.Sections, section("head", Banner, "", []Item{head}))
	}
	for _, v := range []struct {
		view, title string
		kind        SectionKind
	}{
		{"top-songs", "Top Songs", List},
		{"latest-release", "Latest Release", Shelf},
		{"full-albums", "Albums", Shelf},
		{"singles", "Singles & EPs", Shelf},
		{"featured-albums", "Essential Albums", Shelf},
	} {
		if items := inline(arr(d, "views", v.view, "data")); len(items) > 0 {
			p.Sections = append(p.Sections, section(v.view, v.kind, v.title, items))
		}
	}
	return p
}

// MusicVideo assembles a music video with "more by this artist" and "more in
// this genre".
func MusicVideo(body any) Page {
	d := at(body, "data", 0)
	p := New("music-video", str(d, "attributes", "name"))
	if items := itemsOf(body, []any{d}); len(items) > 0 {
		p.Sections = append(p.Sections, section("head", Shelf, "", items))
	}
	for _, v := range [][2]string{{"more-by-artist", "More By This Artist"}, {"more-in-genre", "You Might Also Like"}} {
		data := at(d, "views", v[0])
		if items := itemsOf(data, arr(data, "data")); len(items) > 0 {
			p.Sections = append(p.Sections, section(v[0], Shelf, v[1], items))
		}
	}
	return p
}

// stripTags is the text of an editorial note without its HTML tags.
func stripTags(html string) string {
	var b strings.Builder
	tag := false
	for _, c := range html {
		switch {
		case c == '<':
			tag = true
		case c == '>':
			tag = false
		case !tag:
			b.WriteRune(c)
		}
	}
	return strings.NewReplacer("&amp;", "&", "&quot;", "\"", "&#39;", "'").Replace(b.String())
}
