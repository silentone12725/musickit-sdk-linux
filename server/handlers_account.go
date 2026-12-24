package server

// What a UI needs to act on the listener's account: favourite, suggest less,
// rating, delete from library, playlists, profile name, the next songs of a
// station and the file of an uploaded video. Each asks Apple what the web player
// asks.

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/silentone12725/musickit-sdk-linux/sdk/ampapi"
	"github.com/silentone12725/musickit-sdk-linux/sdk/pages"
)

const accountBodyLimit = 4 << 10

var accountKinds = []string{
	"songs", "albums", "artists", "playlists", "music-videos",
	"library-songs", "library-albums", "library-artists", "library-playlists", "library-music-videos",
}

var videoIDRe = regexp.MustCompile(`^[0-9]{1,32}$`)

func (s *APIServer) registerAccountRoutes(t *routeTable) {
	t.handleFunc("GET /api/v1/account/rating", routeJSON, cors(s.accountRating))
	t.handleFunc("PUT /api/v1/account/favorite", routeJSON, cors(s.accountFavorite))
	t.handleFunc("PUT /api/v1/account/suggest-less", routeJSON, cors(s.accountSuggestLess))
	t.handleFunc("DELETE /api/v1/account/library/{kind}/{id}", routeJSON, cors(s.accountLibraryDelete))
	t.handleFunc("GET /api/v1/account/playlists", routeJSON, cors(s.accountPlaylists))
	t.handleFunc("GET /api/v1/account/profile", routeJSON, cors(s.accountProfile))
	t.handleFunc("POST /api/v1/account/stations/{id}/next", routeJSON, cors(s.accountStationNext))
	t.handleFunc("GET /api/v1/account/uploaded-videos/{id}", routeJSON, cors(s.accountUploadedVideo))
}

// account sends one signed-in request, writing the error response itself.
func (s *APIServer) account(w http.ResponseWriter, r *http.Request, method, path string, body []byte) (json.RawMessage, bool) {
	user, ok := s.userToken(w)
	if !ok {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	out, err := ampapi.Do(ctx, method, path, body, s.ensureToken(), user)
	if err != nil {
		http.Error(w, "Apple did not accept the request", http.StatusBadGateway)
		return nil, false
	}
	return out, true
}

func (s *APIServer) accountJSON(w http.ResponseWriter, r *http.Request, method, path string, body []byte, v any) bool {
	out, ok := s.account(w, r, method, path, body)
	if !ok {
		return false
	}
	if err := json.Unmarshal(out, v); err != nil {
		http.Error(w, "Apple's answer was not JSON", http.StatusBadGateway)
		return false
	}
	return true
}

func validItem(w http.ResponseWriter, kind, id string) bool {
	if slices.Contains(accountKinds, kind) && catalogIDRe.MatchString(id) {
		return true
	}
	http.Error(w, "invalid kind or id", http.StatusBadRequest)
	return false
}

type accountChange struct {
	Kind *string `json:"kind"`
	ID   *string `json:"id"`
	On   *bool   `json:"on"`
}

func changeBody(w http.ResponseWriter, r *http.Request) (kind, id string, on, ok bool) {
	var c accountChange
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, accountBodyLimit))
	if err != nil || json.Unmarshal(b, &c) != nil || c.Kind == nil || c.ID == nil || c.On == nil {
		http.Error(w, `expected {"kind":…,"id":…,"on":true|false}`, http.StatusBadRequest)
		return "", "", false, false
	}
	return *c.Kind, *c.ID, *c.On, validItem(w, *c.Kind, *c.ID)
}

func (s *APIServer) accountDone(w http.ResponseWriter, r *http.Request, method, path string, body []byte) {
	if _, ok := s.account(w, r, method, path, body); ok {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

func (s *APIServer) accountFavorite(w http.ResponseWriter, r *http.Request) {
	kind, id, on, ok := changeBody(w, r)
	if !ok {
		return
	}
	method := http.MethodDelete
	if on {
		method = http.MethodPost
	}
	s.accountDone(w, r, method, "/v1/me/favorites?ids["+kind+"]="+id, nil)
}

// accountSuggestLess: "Suggest Less" is a rating of -1; on=false removes it.
func (s *APIServer) accountSuggestLess(w http.ResponseWriter, r *http.Request) {
	kind, id, on, ok := changeBody(w, r)
	if !ok {
		return
	}
	method, body := http.MethodDelete, []byte(nil)
	if on {
		method, body = http.MethodPut, []byte(`{"type":"rating","attributes":{"value":-1}}`)
	}
	s.accountDone(w, r, method, "/v1/me/ratings/"+kind+"/"+id, body)
}

type rated struct {
	Attributes struct {
		PersonalRating *int `json:"personalRating"`
	} `json:"attributes"`
}

// accountRating: 1 a favourite, -1 suggested less, 0 neither.
func (s *APIServer) accountRating(w http.ResponseWriter, r *http.Request) {
	kind, id := r.URL.Query().Get("kind"), r.URL.Query().Get("id")
	if !validItem(w, kind, id) {
		return
	}
	base := "/v1/catalog/" + s.country()
	if strings.HasPrefix(kind, "library-") {
		base = "/v1/me/library"
	}
	path := base + "?platform=web&omit[resource]=autos&relate=library&ids[" + kind + "]=" + id + "&fields[" + kind + "]=personalRating"
	var v struct {
		Resources map[string]map[string]rated `json:"resources"`
		Data      []rated                     `json:"data"`
	}
	if !s.accountJSON(w, r, http.MethodGet, path, nil, &v) {
		return
	}
	rating := v.Resources[kind][id].Attributes.PersonalRating
	if rating == nil && len(v.Data) > 0 {
		rating = v.Data[0].Attributes.PersonalRating
	}
	n := 0
	if rating != nil {
		n = *rating
	}
	writeJSON(w, http.StatusOK, map[string]any{"rating": n})
}

func (s *APIServer) accountLibraryDelete(w http.ResponseWriter, r *http.Request) {
	kind, id := r.PathValue("kind"), r.PathValue("id")
	if !validItem(w, kind, id) {
		return
	}
	// The route's kind is the library's own name for it: "songs", not "library-songs".
	s.accountDone(w, r, http.MethodDelete, "/v1/me/library/"+strings.TrimPrefix(kind, "library-")+"/"+id, nil)
}

func (s *APIServer) accountPlaylists(w http.ResponseWriter, r *http.Request) {
	var v struct {
		Data []struct {
			ID         any `json:"id"`
			Attributes struct {
				Name    any `json:"name"`
				CanEdit any `json:"canEdit"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if !s.accountJSON(w, r, http.MethodGet, "/v1/me/library/playlists?limit=100", nil, &v) {
		return
	}
	list := []map[string]any{}
	for _, p := range v.Data {
		list = append(list, map[string]any{"id": p.ID, "name": p.Attributes.Name, "canEdit": p.Attributes.CanEdit})
	}
	writeJSON(w, http.StatusOK, map[string]any{"playlists": list})
}

func (s *APIServer) accountProfile(w http.ResponseWriter, r *http.Request) {
	var v struct {
		Data []struct {
			Attributes struct {
				Name any `json:"name"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if !s.accountJSON(w, r, http.MethodGet, "/v1/me/social-profile", nil, &v) {
		return
	}
	var name any
	if len(v.Data) > 0 {
		name = v.Data[0].Attributes.Name
	}
	writeJSON(w, http.StatusOK, map[string]any{"name": name})
}

// accountStationNext is the next songs of a station. Apple answers differently
// every time: ask again before the queue runs out.
func (s *APIServer) accountStationNext(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !catalogIDRe.MatchString(id) {
		http.Error(w, "invalid station id", http.StatusBadRequest)
		return
	}
	out, ok := s.account(w, r, http.MethodPost, "/v1/me/stations/next-tracks/"+id+"?limit=10", []byte("{}"))
	if !ok {
		return
	}
	next, err := pages.Decode(out)
	if err != nil {
		http.Error(w, "Apple's answer was not JSON", http.StatusBadGateway)
		return
	}
	items := []pages.Item{}
	for _, sec := range pages.Playlist(nil, next).Sections {
		for _, it := range sec.Items {
			if strings.Contains(it.Kind, "song") {
				items = append(items, it)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// accountUploadedVideo is the address of an uploaded video's file (it carries a
// key that expires: ask again each time).
func (s *APIServer) accountUploadedVideo(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !videoIDRe.MatchString(id) {
		http.Error(w, "invalid video id", http.StatusBadRequest)
		return
	}
	var v struct {
		Data []struct {
			Attributes struct {
				AssetTokens map[string]any `json:"assetTokens"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if !s.accountJSON(w, r, http.MethodGet, "/v1/catalog/"+s.country()+"/uploaded-videos/"+id, nil, &v) {
		return
	}
	height, err := strconv.Atoi(r.URL.Query().Get("maxHeight"))
	if err != nil {
		height = 1080
	}
	var url string
	if len(v.Data) > 0 {
		url = pickVideoURL(v.Data[0].Attributes.AssetTokens, height)
	}
	if url == "" {
		http.Error(w, "this video has no file to play", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"url": url})
}

// pickVideoURL is the best file within maxHeight: the 1080p one from 1000 up,
// the 720-wide one from 540, else the 480p one; "" when there is no https file.
func pickVideoURL(tokens map[string]any, maxHeight int) string {
	order := []string{"sdVideo", "sd480pVideo", "1080pHdVideo"}
	if maxHeight >= 1000 {
		order = []string{"1080pHdVideo", "sd480pVideo", "sdVideo"}
	} else if maxHeight >= 540 {
		order = []string{"sd480pVideo", "sdVideo", "1080pHdVideo"}
	}
	for _, k := range order {
		if u, ok := tokens[k].(string); ok {
			if strings.HasPrefix(u, "https://") {
				return u
			}
			return ""
		}
	}
	return ""
}
