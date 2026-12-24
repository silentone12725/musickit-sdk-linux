package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
)

// apple answers every Apple request with status and body and records them.
func appleFake(t *testing.T, status int, body string) *[]*http.Request {
	t.Helper()
	var seen []*http.Request
	fakeNet(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(strings.NewReader(string(b)))
		seen = append(seen, r)
		w.WriteHeader(status)
		io.WriteString(w, body)
	})
	return &seen
}

func pageServer(signedIn bool) *APIServer {
	s := &APIServer{}
	s.setToken("dev-token")
	if signedIn {
		s.setMusicUserToken("user-token")
	}
	return s
}

func recorded(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("../sdk/pages/testdata/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestPublicPages(t *testing.T) {
	for _, c := range []struct{ route, fixture, want string }{
		{"/api/v1/pages/search?term=khat&limit=4", "search", `"kind":"search.results"`},
		{"/api/v1/pages/search/landing", "landing", `"kind":"search.landing"`},
		{"/api/v1/pages/search/suggestions?term=kh", "suggest", `"terms":[{`},
		{"/api/v1/pages/charts", "charts", `"kind":"charts"`},
		{"/api/v1/pages/new", "browse", `"kind":"new"`},
		{"/api/v1/pages/radio", "browse", `"kind":"new"`},
	} {
		seen := appleFake(t, 200, recorded(t, c.fixture))
		rec := serveAPI(pageServer(false), "GET", c.route, "")
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s: %d %.200s", c.route, rec.Code, rec.Body)
		}
		if len(*seen) != 1 || (*seen)[0].Header.Get("Music-User-Token") != "" ||
			!strings.Contains((*seen)[0].URL.Path, "/us") {
			t.Errorf("%s asked %v", c.route, *seen)
		}
	}
}

func TestPersonalPagesNeedTheUserAndSendTheToken(t *testing.T) {
	seen := appleFake(t, 200, `{"data":[]}`)
	for _, route := range []string{"home", "search?term=x&scope=library", "library", "library/albums", "history", "recommendation/abc", "playlist/p.abc"} {
		if rec := serveAPI(pageServer(false), "GET", "/api/v1/pages/"+route, ""); rec.Code != 401 {
			t.Errorf("%s signed out: %d", route, rec.Code)
		}
	}
	if len(*seen) != 0 {
		t.Fatalf("signed-out requests reached Apple: %d", len(*seen))
	}
	for _, route := range []string{"home", "library", "library/albums?limit=10&offset=20&sort=-dateAdded", "history", "playlist/p.abc"} {
		if rec := serveAPI(pageServer(true), "GET", "/api/v1/pages/"+route, ""); rec.Code != 200 {
			t.Errorf("%s: %d %s", route, rec.Code, rec.Body)
		}
	}
	for _, r := range *seen {
		if r.Header.Get("Music-User-Token") != "user-token" || r.Header.Get("Authorization") != "Bearer dev-token" {
			t.Errorf("headers of %s", r.URL)
		}
	}
	q, _ := url.ParseQuery((*seen)[0].URL.RawQuery)
	if (*seen)[0].URL.Path != "/v1/me/recommendations" || q.Get("name") != "listen-now" {
		t.Errorf("home asked %s", (*seen)[0].URL)
	}
}

func TestPagesRefuseNonsense(t *testing.T) {
	seen := appleFake(t, 200, `{}`)
	for _, route := range []string{
		"search", "search?term=%20", "search?term=x&types=../x", "search/suggestions",
		"search?term=" + strings.Repeat("a", 201), "library/bogus", "library/albums?limit=0",
		"library/albums?offset=-1", "library/albums?sort=a%26b", "album/a%20b", "charts?genre=a%20b",
		"new?sf=a%2Fb",
	} {
		rec := serveAPI(pageServer(true), "GET", "/api/v1/pages/"+route, "")
		if rec.Code != 400 && rec.Code != 404 {
			t.Errorf("%s: %d", route, rec.Code)
		}
	}
	if len(*seen) != 0 {
		t.Errorf("invalid requests reached Apple: %d", len(*seen))
	}
}

func TestPageUpstreamErrors(t *testing.T) {
	for upstream, want := range map[int]int{401: 401, 403: 403, 404: 404, 500: 502} {
		appleFake(t, upstream, `{}`)
		if rec := serveAPI(pageServer(true), "GET", "/api/v1/pages/history", ""); rec.Code != want {
			t.Errorf("%d: got %d want %d", upstream, rec.Code, want)
		}
	}
}

func TestPlaylistPageFollowsNext(t *testing.T) {
	var offsets []string
	fakeNet(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case !strings.HasSuffix(r.URL.Path, "/tracks"):
			io.WriteString(w, `{"data":[{"id":"pl.1","type":"playlists","attributes":{"name":"Mix"},"relationships":{"tracks":{"next":"x","data":[{"id":"1","type":"songs","attributes":{"name":"A"}}]}}}]}`)
		default:
			offsets = append(offsets, r.URL.Query().Get("offset"))
			io.WriteString(w, `{"data":[{"id":"2","type":"songs","attributes":{"name":"B"}}]}`)
		}
	})
	rec := serveAPI(pageServer(false), "GET", "/api/v1/pages/playlist/pl.1", "")
	if rec.Code != 200 || strings.Join(offsets, ",") != "1" || !strings.Contains(rec.Body.String(), `"name":"B"`) {
		t.Errorf("%d %v %s", rec.Code, offsets, rec.Body)
	}
}

func TestAccountBadInputAndSignedOut(t *testing.T) {
	seen := appleFake(t, 200, `{}`)
	for _, c := range []struct{ method, path, body string }{
		{"PUT", "favorite", "nope"},
		{"PUT", "favorite", `{"kind":"songs","id":"1&x=2","on":true}`},
		{"PUT", "favorite", `{"kind":"songs","id":"1"}`},
		{"PUT", "suggest-less", `{"kind":"accounts","id":"1","on":true}`},
		{"GET", "rating?kind=songs&id=a%20b", ""},
		{"DELETE", "library/nothing/1", ""},
		{"GET", "uploaded-videos/abc", ""},
	} {
		if rec := serveAPI(pageServer(true), c.method, "/api/v1/account/"+c.path, c.body); rec.Code != 400 {
			t.Errorf("%s %s: %d", c.method, c.path, rec.Code)
		}
	}
	for _, c := range []struct{ method, path, body string }{
		{"PUT", "favorite", `{"kind":"songs","id":"1","on":true}`},
		{"GET", "playlists", ""},
		{"POST", "stations/ra.1/next", ""},
	} {
		if rec := serveAPI(pageServer(false), c.method, "/api/v1/account/"+c.path, c.body); rec.Code != 401 {
			t.Errorf("signed out %s: %d", c.path, rec.Code)
		}
	}
	if len(*seen) != 0 {
		t.Errorf("reached Apple: %d", len(*seen))
	}
}

func TestAccountRequests(t *testing.T) {
	for _, c := range []struct{ method, path, body, apple, reply, wantMethod, wantURI, want string }{
		{"PUT", "favorite", `{"kind":"songs","id":"1","on":true}`, "", "", "POST", "/v1/me/favorites?ids[songs]=1", `"ok":true`},
		{"PUT", "suggest-less", `{"kind":"albums","id":"2","on":false}`, "", "", "DELETE", "/v1/me/ratings/albums/2", `"ok":true`},
		{"DELETE", "library/library-songs/i.1", "", "", "", "DELETE", "/v1/me/library/songs/i.1", `"ok":true`},
		{"GET", "rating?kind=songs&id=1", "", `{"resources":{"songs":{"1":{"attributes":{"personalRating":-1}}}}}`, "", "GET", "/v1/catalog/us?", `"rating":-1`},
		{"GET", "playlists", "", `{"data":[{"id":"p.1","attributes":{"name":"N","canEdit":true}}]}`, "", "GET", "/v1/me/library/playlists?limit=100", `"canEdit":true`},
		{"GET", "profile", "", `{"data":[{"attributes":{"name":"Ann"}}]}`, "", "GET", "/v1/me/social-profile", `"name":"Ann"`},
		{"POST", "stations/ra.1/next", "", `{"data":[{"id":"5","type":"songs","attributes":{"name":"Next"}}]}`, "", "POST", "/v1/me/stations/next-tracks/ra.1?limit=10", `"name":"Next"`},
		{"GET", "uploaded-videos/9?maxHeight=400", "", `{"data":[{"attributes":{"assetTokens":{"1080pHdVideo":"https://a/1080","sdVideo":"https://a/sd"}}}]}`, "", "GET", "/v1/catalog/us/uploaded-videos/9", `"url":"https://a/sd"`},
	} {
		seen := appleFake(t, 200, c.apple)
		rec := serveAPI(pageServer(true), c.method, "/api/v1/account/"+c.path, c.body)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s: %d %s", c.path, rec.Code, rec.Body)
			continue
		}
		got := (*seen)[0]
		if got.Method != c.wantMethod || !strings.HasPrefix(got.URL.RequestURI(), c.wantURI) || got.Header.Get("Music-User-Token") != "user-token" {
			t.Errorf("%s asked %s %s", c.path, got.Method, got.URL.RequestURI())
		}
	}
	appleFake(t, 500, `{}`)
	if rec := serveAPI(pageServer(true), "GET", "/api/v1/account/playlists", ""); rec.Code != 502 {
		t.Errorf("upstream failure: %d", rec.Code)
	}
}

func TestPickVideoURLRefusesNonHTTPS(t *testing.T) {
	var tokens map[string]any
	json.Unmarshal([]byte(`{"sdVideo":"file:///etc/passwd"}`), &tokens)
	if got := pickVideoURL(tokens, 400); got != "" {
		t.Errorf("got %q", got)
	}
}

func TestUIDirIsServed(t *testing.T) {
	t.Setenv("MUSICKIT_UI_DIR", "../examples/web-ui")
	rec := serveAPI(&APIServer{}, "GET", "/ui/", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "musickit-sdk-linux example") {
		t.Errorf("%d", rec.Code)
	}
}
