package server

// Pages for a UI: Home, New, Radio, Charts, Search, detail pages and the user's
// library and history, as ready-made sections of items (sdk/pages). Each route
// asks Apple for what the web player asks for and returns the assembled page.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/silentone12725/musickit-sdk-linux/sdk/ampapi"
	"github.com/silentone12725/musickit-sdk-linux/sdk/pages"
)

// homeKinds are the shelf kinds Home asks Apple for (the ones sdk/pages draws).
const homeKinds = "MusicSuperHeroShelf,MusicNotesHeroShelf,MusicCoverShelf,MusicCardShelf,MusicCircleCoverShelf," +
	"MusicCoverGrid,MusicHorizontalLockupGrid,MusicCircleCoverGrid,MusicNamedBrickShelf"

// maxPlaylist is the most songs of one playlist that are fetched.
const maxPlaylist = 2000

func (s *APIServer) registerPageRoutes(t *routeTable) {
	t.handleFunc("GET /api/v1/pages/home", routeJSON, cors(s.pageHome))
	t.handleFunc("GET /api/v1/pages/recommendation/{id}", routeJSON, cors(s.pageSeeAll))
	t.handleFunc("GET /api/v1/pages/new", routeJSON, cors(s.pageNew))
	t.handleFunc("GET /api/v1/pages/radio", routeJSON, cors(s.pageRadio))
	t.handleFunc("GET /api/v1/pages/charts", routeJSON, cors(s.pageCharts))
	t.handleFunc("GET /api/v1/pages/genres", routeJSON, cors(s.pageGenres))
	t.handleFunc("GET /api/v1/pages/search", routeJSON, cors(s.pageSearch))
	t.handleFunc("GET /api/v1/pages/search/landing", routeJSON, cors(s.pageLanding))
	t.handleFunc("GET /api/v1/pages/search/suggestions", routeJSON, cors(s.pageSuggestions))
	t.handleFunc("GET /api/v1/pages/album/{id}", routeJSON, cors(s.pageAlbum))
	t.handleFunc("GET /api/v1/pages/artist/{id}", routeJSON, cors(s.pageArtist))
	t.handleFunc("GET /api/v1/pages/playlist/{id}", routeJSON, cors(s.pagePlaylist))
	t.handleFunc("GET /api/v1/pages/room/{id}", routeJSON, cors(s.pageRoom))
	t.handleFunc("GET /api/v1/pages/music-video/{id}", routeJSON, cors(s.pageMusicVideo))
	t.handleFunc("GET /api/v1/pages/library", routeJSON, cors(s.pageLibraryRecent))
	t.handleFunc("GET /api/v1/pages/library/{kind}", routeJSON, cors(s.pageLibraryList))
	t.handleFunc("GET /api/v1/pages/history", routeJSON, cors(s.pageHistory))
}

// ── helpers ─────────────────────────────────────────────────────────────────

// country is the two-letter storefront Apple's paths take, "us" when the
// session's is not one.
func (s *APIServer) country() string {
	sf := strings.ToLower(s.storefront())
	if len(sf) == 2 && sf[0] >= 'a' && sf[0] <= 'z' && sf[1] >= 'a' && sf[1] <= 'z' {
		return sf
	}
	return "us"
}

// pageStorefront is ?sf=, else the signed-in storefront; it writes the 400.
func (s *APIServer) pageStorefront(w http.ResponseWriter, r *http.Request) (string, bool) {
	sf := r.URL.Query().Get("sf")
	if sf == "" {
		sf = s.country()
	}
	if !catalogIDRe.MatchString(sf) {
		http.Error(w, "invalid storefront", http.StatusBadRequest)
		return "", false
	}
	return sf, true
}

// userToken is the listener's token; it writes the 401 a signed-out request gets.
func (s *APIServer) userToken(w http.ResponseWriter) (string, bool) {
	t := s.musicUserToken()
	if t == "" {
		http.Error(w, "no Music-User-Token available; sign in first", http.StatusUnauthorized)
		return "", false
	}
	return t, true
}

func pathID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := r.PathValue("id")
	if !catalogIDRe.MatchString(id) {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return "", false
	}
	return id, true
}

// intParam is an optional integer query value within lo..hi, def when absent.
func intParam(w http.ResponseWriter, r *http.Request, name string, lo, hi, def int) (string, bool) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return strconv.Itoa(def), true
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < lo || n > hi {
		http.Error(w, fmt.Sprintf("%s must be %d-%d", name, lo, hi), http.StatusBadRequest)
		return "", false
	}
	return strconv.Itoa(n), true
}

// searchTerm is the term being searched: required, one line, bounded.
func searchTerm(w http.ResponseWriter, r *http.Request) (string, bool) {
	t := strings.TrimSpace(r.URL.Query().Get("term"))
	if t == "" || utf8.RuneCountInString(t) > 200 || strings.ContainsFunc(t, unicode.IsControl) {
		http.Error(w, "term must be 1-200 characters", http.StatusBadRequest)
		return "", false
	}
	return t, true
}

// query builds url.Values from key, value pairs.
func query(kv ...string) url.Values {
	q := url.Values{}
	for i := 0; i+1 < len(kv); i += 2 {
		q.Set(kv[i], kv[i+1])
	}
	return q
}

// appleGet fetches and decodes path. user adds the listener's token.
func (s *APIServer) appleGet(r *http.Request, path string, q url.Values, user string) (any, error) {
	ask := func(user string) (json.RawMessage, error) {
		return ampapi.Do(r.Context(), http.MethodGet, path+"?"+q.Encode(), nil, s.ensureToken(), user)
	}
	body, err := ask(user)
	// A refused account token is renewed and the request asked once more.
	var se *ampapi.StatusError
	if errors.As(err, &se) && (se.Status == http.StatusUnauthorized || se.Status == http.StatusForbidden) {
		if next := s.renewedUserToken(user); next != "" {
			body, err = ask(next)
		}
	}
	if err != nil {
		return nil, err
	}
	return pages.Decode(body)
}

// fetch is appleGet that writes the error response a failed request deserves.
func (s *APIServer) fetch(w http.ResponseWriter, r *http.Request, path string, q url.Values, user, what string) (any, bool) {
	v, err := s.appleGet(r, path, q, user)
	if err == nil {
		return v, true
	}
	var se *ampapi.StatusError
	switch {
	case errors.As(err, &se) && (se.Status == http.StatusUnauthorized || se.Status == http.StatusForbidden):
		http.Error(w, "apple music rejected the user token", se.Status)
	case errors.As(err, &se) && se.Status == http.StatusNotFound:
		http.Error(w, what+" not found", http.StatusNotFound)
	default:
		http.Error(w, what+" fetch failed: "+err.Error(), http.StatusBadGateway)
	}
	return nil, false
}

// ── Home and the search landing ─────────────────────────────────────────────

func (s *APIServer) pageHome(w http.ResponseWriter, r *http.Request) {
	user, ok := s.userToken(w)
	if !ok {
		return
	}
	limit, ok := intParam(w, r, "limit", 1, 50, 30)
	if !ok {
		return
	}
	body, ok := s.fetch(w, r, "/v1/me/recommendations", query(
		"name", "listen-now",
		"platform", "web",
		"format[resources]", "map",
		"timezone", "+00:00",
		"types", "albums,artists,library-albums,library-playlists,music-videos,playlists,songs,stations",
		"l", s.lang(r),
		"limit", limit,
		"with", "library",
		"include[personal-recommendation]", "primary-content",
		"include[albums]", "artists",
		"include[library-playlists]", "catalog",
		"include[stations]", "radio-show",
		"extend", "plainEditorialNotes,plainEditorialCard,editorialVideo,editorialArtwork",
		"displayFilter[kind]", homeKinds,
	), user, "home")
	if ok {
		writeJSON(w, http.StatusOK, pages.Recommendations("home", "Home", body))
	}
}

// pageSeeAll is one recommendation in full.
func (s *APIServer) pageSeeAll(w http.ResponseWriter, r *http.Request) {
	user, ok := s.userToken(w)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	body, ok := s.fetch(w, r, "/v1/me/recommendations/"+id+"/view/see-all", query(
		"action", "refresh",
		"platform", "web",
		"l", s.lang(r),
		"include[personal-recommendation]", "contents",
		"limit[contents]", "100",
		"extend", "editorialArtwork,plainEditorialNotes",
	), user, "recommendation")
	if ok {
		writeJSON(w, http.StatusOK, pages.SeeAll(body))
	}
}

// pageLanding is the Search tab before anything is typed: the browse categories.
func (s *APIServer) pageLanding(w http.ResponseWriter, r *http.Request) {
	sf, ok := s.pageStorefront(w, r)
	if !ok {
		return
	}
	body, ok := s.fetch(w, r, "/v1/recommendations/"+sf, query(
		"name", "search-landing",
		"platform", "web",
		"l", s.lang(r),
		"types", "editorial-items,activities,apple-curators",
	), s.musicUserToken(), "search landing")
	if ok {
		writeJSON(w, http.StatusOK, pages.Recommendations("search.landing", "Search", body))
	}
}

// ── New, Radio, Charts ──────────────────────────────────────────────────────

func (s *APIServer) pageNew(w http.ResponseWriter, r *http.Request) {
	sf, ok := s.pageStorefront(w, r)
	if !ok {
		return
	}
	user, tabs := s.musicUserToken(), "subscriber"
	if user == "" {
		tabs = "nonsubscriber"
	}
	body, ok := s.fetch(w, r, "/v1/editorial/"+sf+"/groupings", query(
		"name", "music",
		"platform", "web",
		"l", s.lang(r),
		"tabs", tabs,
		"extend", "editorialArtwork,plainEditorialNotes",
		"art[url]", "f",
	), user, "new")
	if ok {
		writeJSON(w, http.StatusOK, pages.Browse("New", body))
	}
}

// pageRadio is the Radio tab. The unnamed "on air" shelf (display kind 488) is
// given its title; a shelf the web does not draw (316) is left out.
func (s *APIServer) pageRadio(w http.ResponseWriter, r *http.Request) {
	sf, ok := s.pageStorefront(w, r)
	if !ok {
		return
	}
	body, ok := s.fetch(w, r, "/v1/editorial/"+sf+"/groupings", query(
		"name", "radio",
		"platform", "web",
		"l", s.lang(r),
		"tabs", "subscriber",
		"extend", "editorialArtwork,editorialVideo,plainEditorialNotes",
	), "", "radio")
	if !ok {
		return
	}
	page := pages.Browse("Radio", body)
	kept := []pages.Section{}
	for _, sec := range page.Sections {
		if sec.Display == "316" {
			continue
		}
		if sec.Display == "488" && sec.Title == "" {
			sec.Title = "On Air Now"
		}
		kept = append(kept, sec)
	}
	page.Sections = kept
	writeJSON(w, http.StatusOK, page)
}

func (s *APIServer) pageCharts(w http.ResponseWriter, r *http.Request) {
	sf, ok := s.pageStorefront(w, r)
	if !ok {
		return
	}
	limit, ok := intParam(w, r, "limit", 1, 50, 25)
	if !ok {
		return
	}
	q := query(
		"types", "songs,albums,playlists,music-videos",
		"l", s.lang(r),
		"limit", limit,
		"include[songs]", "albums,artists",
	)
	if genre := r.URL.Query().Get("genre"); genre != "" {
		if !catalogIDRe.MatchString(genre) {
			http.Error(w, "invalid genre", http.StatusBadRequest)
			return
		}
		q.Set("genre", genre)
	}
	if body, ok := s.fetch(w, r, "/v1/catalog/"+sf+"/charts", q, "", "charts"); ok {
		writeJSON(w, http.StatusOK, pages.Charts("Charts", body))
	}
}

// pageGenres is the category tiles: each opens the charts of that genre.
func (s *APIServer) pageGenres(w http.ResponseWriter, r *http.Request) {
	sf, ok := s.pageStorefront(w, r)
	if !ok {
		return
	}
	if body, ok := s.fetch(w, r, "/v1/catalog/"+sf+"/genres", query("l", s.lang(r)), "", "genres"); ok {
		writeJSON(w, http.StatusOK, pages.Genres("Genres", body))
	}
}

// ── Search ──────────────────────────────────────────────────────────────────

func (s *APIServer) pageSuggestions(w http.ResponseWriter, r *http.Request) {
	sf, ok := s.pageStorefront(w, r)
	if !ok {
		return
	}
	term, ok := searchTerm(w, r)
	if !ok {
		return
	}
	body, ok := s.fetch(w, r, "/v1/catalog/"+sf+"/search/suggestions", query(
		"term", term,
		"l", s.lang(r),
		"kinds", "terms,topResults",
		"limit[results:terms]", "5",
		"limit[results:topResults]", "10",
		"types", "songs,albums,artists,playlists,music-videos",
	), s.musicUserToken(), "suggestions")
	if ok {
		writeJSON(w, http.StatusOK, pages.Suggestions(body))
	}
}

// pageSearch searches the catalog or (scope=library) the user's library.
func (s *APIServer) pageSearch(w http.ResponseWriter, r *http.Request) {
	sf, ok := s.pageStorefront(w, r)
	if !ok {
		return
	}
	term, ok := searchTerm(w, r)
	if !ok {
		return
	}
	library := r.URL.Query().Get("scope") == "library"
	types := r.URL.Query().Get("types")
	if types != "" && !typesFilterRe.MatchString(types) {
		http.Error(w, "invalid types filter", http.StatusBadRequest)
		return
	}
	limit, ok := intParam(w, r, "limit", 1, 50, 21)
	if !ok {
		return
	}
	offset, ok := intParam(w, r, "offset", 0, 10000, 0)
	if !ok {
		return
	}
	path, user, kind := "/v1/catalog/"+sf+"/search", s.musicUserToken(), "search.results"
	def := "songs,albums,artists,playlists,music-videos"
	if library {
		path, kind = "/v1/me/library/search", "search.library"
		def = "library-songs,library-albums,library-artists,library-playlists,library-music-videos"
		if user, ok = s.userToken(w); !ok {
			return
		}
	}
	if types == "" {
		types = def
	}
	body, ok := s.fetch(w, r, path, query("term", term, "types", types, "l", s.lang(r), "limit", limit, "offset", offset), user, "search")
	if ok {
		writeJSON(w, http.StatusOK, pages.Search(kind, term, body))
	}
}

// ── The user's library and history ──────────────────────────────────────────

// pageLibraryRecent is the Library tab's landing: what was added lately.
func (s *APIServer) pageLibraryRecent(w http.ResponseWriter, r *http.Request) {
	user, ok := s.userToken(w)
	if !ok {
		return
	}
	limit, ok := intParam(w, r, "limit", 1, 50, 25)
	if !ok {
		return
	}
	body, ok := s.fetch(w, r, "/v1/me/library/recently-added", query(
		"platform", "web",
		"l", s.lang(r),
		"limit", limit,
		"includeOnly", "catalog,artists",
		"include[library-albums]", "artists",
		"include[library-artists]", "catalog",
	), user, "recently added")
	if ok {
		writeJSON(w, http.StatusOK, pages.Flat("library.recent", "Recently Added", pages.Grid, body))
	}
}

var (
	libraryLists = map[string]struct {
		title string
		shape pages.SectionKind
	}{
		"albums":       {"Albums", pages.Grid},
		"artists":      {"Artists", pages.Grid},
		"songs":        {"Songs", pages.List},
		"playlists":    {"Playlists", pages.Grid},
		"music-videos": {"Music Videos", pages.Grid},
	}
)

// pageLibraryList is one library list, a page at a time.
func (s *APIServer) pageLibraryList(w http.ResponseWriter, r *http.Request) {
	user, ok := s.userToken(w)
	if !ok {
		return
	}
	kind := r.PathValue("kind")
	list, known := libraryLists[kind]
	if !known {
		http.Error(w, "unknown library list", http.StatusNotFound)
		return
	}
	limit, ok := intParam(w, r, "limit", 1, 100, 50)
	if !ok {
		return
	}
	offset, ok := intParam(w, r, "offset", 0, 100_000, 0)
	if !ok {
		return
	}
	q := query("platform", "web", "l", s.lang(r), "limit", limit, "offset", offset, "include", "catalog", "meta", "sorts")
	if sort := r.URL.Query().Get("sort"); sort != "" {
		if len(sort) > 32 || strings.ContainsFunc(sort, func(c rune) bool {
			return c != '-' && (c > unicode.MaxASCII || !unicode.IsLetter(c) && !unicode.IsDigit(c))
		}) {
			http.Error(w, "invalid sort", http.StatusBadRequest)
			return
		}
		q.Set("sort", sort)
	}
	if body, ok := s.fetch(w, r, "/v1/me/library/"+kind, q, user, "library"); ok {
		writeJSON(w, http.StatusOK, pages.Flat("library."+kind, list.title, list.shape, body))
	}
}

// pageHistory is heavy rotation and recently played, as two shelves.
func (s *APIServer) pageHistory(w http.ResponseWriter, r *http.Request) {
	user, ok := s.userToken(w)
	if !ok {
		return
	}
	q := query("l", s.lang(r), "limit", "10", "platform", "web")
	page := pages.New("history", "History")
	for _, f := range [][3]string{
		{"heavy-rotation", "Heavy Rotation", "/v1/me/history/heavy-rotation"},
		{"recently-played", "Recently Played", "/v1/me/recent/played"},
	} {
		body, ok := s.fetch(w, r, f[2], q, user, f[1])
		if !ok {
			return
		}
		if sec, ok := pages.HistorySection(f[0], f[1], body); ok {
			page.Sections = append(page.Sections, sec)
		}
	}
	writeJSON(w, http.StatusOK, page)
}

// ── Detail pages ────────────────────────────────────────────────────────────

// detail resolves what every catalog detail route needs.
func (s *APIServer) detail(w http.ResponseWriter, r *http.Request) (sf, id string, ok bool) {
	if id, ok = pathID(w, r); !ok {
		return "", "", false
	}
	sf, ok = s.pageStorefront(w, r)
	return sf, id, ok
}

func (s *APIServer) pageAlbum(w http.ResponseWriter, r *http.Request) {
	sf, id, ok := s.detail(w, r)
	if !ok {
		return
	}
	body, ok := s.fetch(w, r, "/v1/catalog/"+sf+"/albums/"+id,
		query("include", "tracks,artists", "l", s.lang(r), "extend", "editorialNotes,editorialVideo"), "", "album")
	if ok {
		writeJSON(w, http.StatusOK, pages.Album(body))
	}
}

func (s *APIServer) pageArtist(w http.ResponseWriter, r *http.Request) {
	sf, id, ok := s.detail(w, r)
	if !ok {
		return
	}
	body, ok := s.fetch(w, r, "/v1/catalog/"+sf+"/artists/"+id, query(
		"views", "top-songs,latest-release,full-albums,singles,featured-albums",
		"l", s.lang(r),
		"limit[artists:top-songs]", "10",
		"extend", "editorialVideo",
	), "", "artist")
	if ok {
		writeJSON(w, http.StatusOK, pages.Artist(body))
	}
}

// restOf appends to a track list the pages after its first (Apple names one in
// "next"). A page that fails ends the list there.
func restOf(list any, page func(offset string) any) any {
	m, _ := list.(map[string]any)
	for m != nil {
		if _, more := m["next"].(string); !more {
			break
		}
		have, _ := m["data"].([]any)
		if len(have) == 0 || len(have) >= maxPlaylist {
			break
		}
		next, _ := page(strconv.Itoa(len(have))).(map[string]any)
		data, _ := next["data"].([]any)
		if len(data) == 0 {
			break
		}
		m["data"] = append(have, data...)
		m["next"] = next["next"]
	}
	return list
}

// pagePlaylist is a catalog playlist (pl.), a library playlist (p.) or a library
// album (l.), each with all its tracks.
func (s *APIServer) pagePlaylist(w http.ResponseWriter, r *http.Request) {
	sf, id, ok := s.detail(w, r)
	if !ok {
		return
	}
	l := s.lang(r)
	paged := func(path string, q url.Values, user string) func(string) any {
		return func(offset string) any {
			q.Set("offset", offset)
			v, err := s.appleGet(r, path, q, user)
			if err != nil {
				return nil
			}
			return v
		}
	}
	if strings.HasPrefix(id, "pl.") {
		base := "/v1/catalog/" + sf + "/playlists/" + id
		body, ok := s.fetch(w, r, base,
			query("include", "tracks", "l", l, "extend", "plainEditorialNotes,editorialArtwork,editorialVideo"), "", "playlist")
		if !ok {
			return
		}
		var first any
		if data, _ := body.(map[string]any)["data"].([]any); len(data) > 0 {
			d, _ := data[0].(map[string]any)
			rel, _ := d["relationships"].(map[string]any)
			first = rel["tracks"]
		}
		writeJSON(w, http.StatusOK, pages.Playlist(body, restOf(first, paged(base+"/tracks", query("l", l), ""))))
		return
	}
	user, ok := s.userToken(w)
	if !ok {
		return
	}
	kind := "playlists"
	if strings.HasPrefix(id, "l.") {
		kind = "albums"
	}
	base := "/v1/me/library/" + kind + "/" + id
	head, ok := s.fetch(w, r, base, query("l", l, "include", "catalog"), user, "playlist")
	if !ok {
		return
	}
	q := query("platform", "web", "l", l, "limit", "100", "include", "catalog")
	first, ok := s.fetch(w, r, base+"/tracks", q, user, "playlist tracks")
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, pages.Playlist(head, restOf(first, paged(base+"/tracks", q, user))))
}

// pageRoom is the full list behind a shelf on New or Radio.
func (s *APIServer) pageRoom(w http.ResponseWriter, r *http.Request) {
	sf, id, ok := s.detail(w, r)
	if !ok {
		return
	}
	body, ok := s.fetch(w, r, "/v1/editorial/"+sf+"/rooms/"+id+"/contents",
		query("platform", "web", "l", s.lang(r), "limit", "100", "extend", "editorialArtwork"), "", "room")
	if ok {
		writeJSON(w, http.StatusOK, pages.Flat("room", "", pages.Grid, body))
	}
}

func (s *APIServer) pageMusicVideo(w http.ResponseWriter, r *http.Request) {
	sf, id, ok := s.detail(w, r)
	if !ok {
		return
	}
	body, ok := s.fetch(w, r, "/v1/catalog/"+sf+"/music-videos/"+id,
		query("views", "more-by-artist,more-in-genre", "l", s.lang(r)), "", "music video")
	if ok {
		writeJSON(w, http.StatusOK, pages.MusicVideo(body))
	}
}
