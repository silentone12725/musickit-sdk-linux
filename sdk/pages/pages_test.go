package pages

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

func fixture(t *testing.T, name string) any {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	return dec(t, string(b))
}

func dec(t *testing.T, s string) any {
	t.Helper()
	v, err := Decode([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func titles(p Page) (out []string) {
	for _, s := range p.Sections {
		out = append(out, s.Title)
	}
	return out
}

func names(items []Item) (out []string) {
	for _, i := range items {
		out = append(out, i.Name)
	}
	return out
}

func TestRecordedResponses(t *testing.T) {
	landing := Recommendations("search.landing", "Search", fixture(t, "landing"))
	if len(landing.Sections) != 2 {
		t.Fatalf("landing sections: %d", len(landing.Sections))
	}
	s := landing.Sections[0]
	if s.Kind != Bricks || s.Title != "Browse Categories" || s.Display != "MusicNamedBrickShelf" {
		t.Errorf("landing head: %v %q %q", s.Kind, s.Title, s.Display)
	}
	if !slices.ContainsFunc(s.Items, func(i Item) bool { return i.Name == "Holiday" && i.Kind == "apple-curators" }) ||
		slices.ContainsFunc(s.Items, func(i Item) bool { return i.Artwork == nil }) {
		t.Errorf("landing items: %v", names(s.Items))
	}

	browse := Browse("New", fixture(t, "browse"))
	if browse.Kind != "new" || !slices.Contains(titles(browse), "New This Week") ||
		!slices.ContainsFunc(browse.Sections, func(s Section) bool { return s.Kind == Hero }) ||
		slices.ContainsFunc(browse.Sections, func(s Section) bool { return len(s.Items) == 0 }) {
		t.Errorf("browse: %v", titles(browse))
	}

	search := Search("search.results", "khat", fixture(t, "search"))
	var ids []string
	for _, s := range search.Sections {
		ids = append(ids, s.ID)
	}
	if strings.Join(ids, ",") != "songs,albums,artists,music-videos" {
		t.Fatalf("search order: %v", ids)
	}
	songs := search.Sections[0]
	if songs.Kind != List || songs.Title != "Songs" || songs.NextOffset == nil || *songs.NextOffset != 21 ||
		search.Sections[2].NextOffset != nil || songs.Items[0].DurationMs == nil || songs.Items[0].Play == nil {
		t.Errorf("search songs: %+v", songs)
	}

	sug := Suggestions(fixture(t, "suggest"))
	if !slices.ContainsFunc(sug.Terms, func(x SuggestedTerm) bool { return x.Term == "khalid" }) || len(sug.Top) == 0 {
		t.Errorf("suggestions: %+v", sug.Terms)
	}

	charts := Charts("Charts", fixture(t, "charts"))
	if strings.Join(titles(charts), ",") != "Top Songs,Top Albums,Top Playlists,Top Videos" ||
		charts.Sections[0].Kind != List || charts.Sections[0].ID != "songs:most-played" {
		t.Errorf("charts: %v", titles(charts))
	}
}

func TestEmptyAnswersHaveArraysNotNull(t *testing.T) {
	for _, v := range []any{
		Browse("New", dec(t, `{}`)), Flat("library.songs", "Songs", List, dec(t, `{"data":[]}`)),
		Suggestions(dec(t, `{}`)), Album(dec(t, `{}`)), Artist(dec(t, `{}`)), Genres("G", dec(t, `{}`)),
	} {
		b, err := json.Marshal(v)
		if err != nil || strings.Contains(string(b), "null") {
			t.Errorf("%s %v", b, err)
		}
	}
}

func TestHomeDrawsKnownShelves(t *testing.T) {
	p := Recommendations("home", "Home", dec(t, `{"data":[
		{"id":"a","type":"personal-recommendation","attributes":{"display":{"kind":"MusicSuperHeroShelf"},
			"title":{"stringForDisplay":"Made for You"},"hasSeeAll":true},
		 "relationships":{"contents":{"data":[{"id":"1","type":"playlists"}]}}},
		{"id":"b","type":"personal-recommendation","attributes":{"display":{"kind":"MusicSomethingNew"}},
		 "relationships":{"contents":{"data":[{"id":"1","type":"playlists"}]}}},
		{"id":"c","type":"personal-recommendation","attributes":{"display":{"kind":"MusicCoverShelf"}},
		 "relationships":{"contents":{"data":[]}}},
		{"id":"g","type":"personal-recommendation","attributes":{"display":{"kind":"MusicCoverShelf"},
			"titleWithoutName":{"stringForDisplay":"Because you listened to"}},
		 "relationships":{"primary-content":{"data":[{"attributes":{"name":"Khalid"}}]},"contents":{"data":[
			{"id":"r","type":"personal-recommendation","relationships":{"contents":{"data":[
				{"id":"1","type":"albums","attributes":{"name":"One","contentRating":"explicit"}},
				{"id":"1","type":"albums","attributes":{"name":"One"}}]}}}]}}},
		{"id":"m","type":"marketing-items","attributes":{"title":"Try it","subtitle":"Free"}}
	],"resources":{"playlists":{"1":{"id":"1","type":"playlists","attributes":{"name":"Mix","curatorName":"Apple Music"}}}}}`))
	if len(p.Sections) != 3 {
		t.Fatalf("%v", titles(p))
	}
	hero := p.Sections[0]
	if hero.Kind != Hero || !hero.HasMore || hero.Items[0].Name != "Mix" || hero.Items[0].Subtitle != "Apple Music" ||
		hero.Items[0].Detail != "/api/v1/catalog/playlists/1" {
		t.Errorf("hero: %+v", hero)
	}
	group := p.Sections[1]
	if group.Title != "Because you listened to Khalid" || len(group.Items) != 1 || !group.Items[0].Explicit {
		t.Errorf("group: %+v", group)
	}
	if p.Sections[2].Kind != Banner || p.Sections[2].Subtitle != "Free" {
		t.Errorf("banner: %+v", p.Sections[2])
	}
}

func TestLibraryItems(t *testing.T) {
	p := Flat("library.albums", "Albums", Grid, dec(t, `{"data":[{"id":"l.abc","type":"library-albums",
		"attributes":{"name":"Kept"},"relationships":{"catalog":{"data":[{"id":"123","type":"albums"}]}}}],
		"next":"/v1/me/library/albums?offset=25","meta":{"total":90}}`))
	it := p.Sections[0].Items[0]
	if *p.NextOffset != 25 || *p.Total != 90 || it.CatalogID != "123" || it.Detail != "" {
		t.Errorf("%+v %+v", p, it)
	}
}

func TestDetailPages(t *testing.T) {
	album := Album(dec(t, `{"data":[{"id":"1","type":"albums","attributes":{"name":"Blue","genreNames":["Music","Jazz"],
		"releaseDate":"1959-08-17","editorialNotes":{"short":"A <i>classic</i> record"}},
		"relationships":{"tracks":{"data":[
			{"id":"2","type":"songs","attributes":{"name":"One","durationInMillis":90000,"trackNumber":1}},
			{"id":"3","type":"songs","attributes":{"name":"Two","durationInMillis":90000}},
			{"id":"4","type":"songs","attributes":{}}]}}}]}`))
	head := album.Sections[0]
	if head.Subtitle != "Jazz \u2022 1959 \u2022 2 Songs, 3 Minutes" || head.Display != "A classic record" ||
		len(album.Sections[1].Items) != 2 || *album.Sections[1].Items[0].Track != [2]int64{1, 1} {
		t.Errorf("album: %+v", album)
	}

	pl := Playlist(dec(t, `{"data":[{"id":"p","type":"playlists","attributes":{"name":"Mix","lastModifiedDate":"2024-03-09T00:00:00Z"}}]}`),
		dec(t, `{"data":[{"id":"1","type":"songs","attributes":{"name":"A","durationInMillis":61000}}]}`))
	if pl.Sections[0].Subtitle != "Last Updated Mar 2024 \u2022 1 Songs, 1 minutes" || pl.Sections[1].Items[0].Name != "A" {
		t.Errorf("playlist: %+v", pl)
	}

	artist := Artist(dec(t, `{"data":[{"id":"7","type":"artists","attributes":{"name":"Ann","artwork":{"url":"u"}},"views":{
		"singles":{"data":[{"id":"3","type":"albums","attributes":{"name":"S"}}]},
		"top-songs":{"data":[{"id":"2","type":"songs","attributes":{"name":"T"}}]},"full-albums":{"data":[]}}}]}`))
	if strings.Join(titles(artist), ",") != ",Top Songs,Singles & EPs" || artist.Sections[0].Items[0].HeroArtwork == nil {
		t.Errorf("artist: %v", titles(artist))
	}
}

func TestNestingIsBounded(t *testing.T) {
	leaf := func(n int) string { return fmt.Sprintf(`{"id":"%d","type":"albums","attributes":{"name":"A%d"}}`, n, n) }
	rec := `{"id":"deep","type":"personal-recommendation","attributes":{},"relationships":{"contents":{"data":[` + leaf(99) + `]}}}`
	for n := range 8 {
		attrs := `{}`
		if n == 7 {
			attrs = `{"display":{"kind":"MusicCoverGrid"}}`
		}
		rec = fmt.Sprintf(`{"id":"g%d","type":"personal-recommendation","attributes":%s,"relationships":{"contents":{"data":[%s]},"recommendations":{"data":[%s]}}}`,
			n, attrs, leaf(n), rec)
	}
	p := Recommendations("home", "Home", dec(t, `{"data":[`+rec+`]}`))
	if got := strings.Join(names(p.Sections[0].Items), ","); got != "A7,A6,A5,A4,A3" {
		t.Errorf("got %s", got)
	}
}

func TestGenresHeroLinksAndOffsets(t *testing.T) {
	g := Genres("Genres", dec(t, `{"data":[{"id":"34","type":"genres","attributes":{"name":"Music"}},
		{"id":"14","type":"genres","attributes":{"name":"Pop","parentId":"34"}},
		{"id":"99","type":"genres","attributes":{"name":"Sub","parentId":"14"}}]}`))
	if strings.Join(names(g.Sections[0].Items), ",") != "Pop" || g.Sections[0].Items[0].Detail != "/api/v1/pages/charts?genre=14" {
		t.Errorf("genres: %+v", g)
	}
	card, ok := heroCard(dec(t, `{"id":"9","attributes":{"designTag":"T","artwork":{"url":"u"}},
		"relationships":{"contents":{"data":[{"id":"12","type":"albums"}]}}}`))
	if !ok || card.URL != "https://music.apple.com/us/album/x/12" {
		t.Errorf("hero: %+v", card)
	}
	if n := OffsetOfNext("/v1/x?l=en&offset=21&term=x"); n == nil || *n != 21 || OffsetOfNext("/v1/x") != nil {
		t.Error("offset")
	}
}
