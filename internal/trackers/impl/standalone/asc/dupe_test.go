// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package asc

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/autobrr/upbrr/internal/config"
	"github.com/autobrr/upbrr/internal/trackers/dupe"
	"github.com/autobrr/upbrr/pkg/api"
)

// ranSearchPage mirrors a real /api/v1/torrents response (2026-12-07), with
// hashes and download links replaced.
const ranSearchPage = `{"data":[
{"id":73718,"name":"Ran","title":"Ran.1985.Brazilian.Japanese.1080p.AMZN.WEB-DL.DDP5.1.H.264.DUAL-jus","type":"filmes","category_id":4,"category":"Filmes","indexer_category":"4","year":1985,"season":null,"episode":null,"resolution":"1080p","source":"WEB-DL","languages":["Português (Brasil)","Japonês"],"subtitles":["Português (Brasil)"],"audio":"Dual Áudio","size":13413659516,"num_files":1,"seeders":2,"leechers":0,"grabs":10,"info_hash":"x","imdb_id":"tt0089881","tmdb_id":11645,"tvdb_id":null,"title_id":9856,"published_at":"2026-10-23T01:09:11+00:00","freeleech":false,"double_upload":false,"internal":false,"personal_release":false,"details_url":"https://amigos-share.club/torrents/73718","download_url":"https://amigos-share.club/download/secret"},
{"id":33920,"name":"Ran","title":"Ran.1985.Japanese.REMASTERED.1080p.BluRay.x264-PSYCHD","type":"filmes","category_id":4,"category":"Filmes","indexer_category":"4","year":1985,"season":null,"episode":null,"resolution":"1080p","source":"Encode","languages":["Japonês"],"subtitles":["Português (Brasil)"],"audio":"Legendado","size":17608073238,"num_files":3,"seeders":2,"leechers":0,"grabs":42,"info_hash":"y","imdb_id":"tt0089881","tmdb_id":11645,"tvdb_id":null,"title_id":9856,"published_at":"2024-08-09T23:43:22+00:00","freeleech":true,"double_upload":false,"internal":false,"personal_release":false,"details_url":"https://amigos-share.club/torrents/33920","download_url":"https://amigos-share.club/download/secret"}
],"meta":{"count":2,"per_page":50,"has_more":false,"next_cursor":null},"links":{"next":null}}`

func TestDuplicateSearchUsesIMDbAndMapsAPIResults(t *testing.T) {
	var gotQuery, gotAuth, gotAccept string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery, gotAuth, gotAccept = r.URL.RawQuery, r.Header.Get("Authorization"), r.Header.Get("Accept")
		if r.URL.Path != "/api/v1/torrents" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(ranSearchPage))
	}))
	defer server.Close()

	result := testSearcher(server).Search(context.Background(), api.DuplicateSubject{
		Identity: api.ExternalIdentity{
			IMDBID:   89881,
			TMDBID:   11645,
			Category: api.CanonicalCategoryMovie,
		},
	})
	if result.Disposition() != dupe.DispositionResolved {
		t.Fatalf("disposition=%v code=%q cause=%v", result.Disposition(), result.Code(), result.Cause())
	}
	if gotQuery != "categories%5B%5D=4&imdb=tt0089881&per_page=50" {
		t.Fatalf("query = %q", gotQuery)
	}
	if gotAuth != "Bearer secret" || gotAccept != "application/json" {
		t.Fatalf("auth=%q accept=%q", gotAuth, gotAccept)
	}
	entries := result.Entries()
	if len(entries) != 2 {
		t.Fatalf("entries = %#v", entries)
	}
	web := entries[0]
	if web.ID != "73718" || web.Name != "Ran.1985.Brazilian.Japanese.1080p.AMZN.WEB-DL.DDP5.1.H.264.DUAL-jus" ||
		web.Link != "https://amigos-share.club/torrents/73718" || !web.SizeKnown || web.SizeBytes != 13413659516 ||
		web.FileCount != 1 || web.Res != "1080p" || web.Type != "WEBDL" || web.Download != "" {
		t.Fatalf("unexpected WEB-DL entry: %#v", web)
	}
	if web.Attributes["audio"] != "Dual Áudio" || web.Attributes["languages"] != "Português (Brasil), Japonês" ||
		web.Attributes["subtitles"] != "Português (Brasil)" {
		t.Fatalf("unexpected WEB-DL attributes: %#v", web.Attributes)
	}
	if entries[1].Type != "ENCODE" || entries[1].Attributes["freeleech"] != "true" {
		t.Fatalf("unexpected encode entry: %#v", entries[1])
	}
	search := result.SearchEvidence()
	if !search.Complete || search.WorkScope != dupe.WorkScopeProviderID || search.Pages != 1 {
		t.Fatalf("search evidence = %#v", search)
	}
}

func TestDuplicateSearchFollowsNextLinkOnTheSameHost(t *testing.T) {
	pages := 0
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pages++
		if r.URL.Query().Get("cursor") == "" {
			_, _ = fmt.Fprintf(w, `{"data":[{"id":1,"title":"A.S01.1080p.WEB-DL.DDP5.1.H.264-GRP","resolution":"1080p","source":"WEB-DL","season":1,"size":1,"num_files":10}],"meta":{"count":1,"per_page":50,"has_more":true,"next_cursor":"abc"},"links":{"next":"%s/api/v1/torrents?cursor=abc&tvdb=1"}}`, server.URL)
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":2,"title":"A.S02.1080p.WEB-DL.DDP5.1.H.264-GRP","resolution":"1080p","source":"WEB-DL","season":2,"size":1,"num_files":8}],"meta":{"count":1,"per_page":50,"has_more":false,"next_cursor":null},"links":{"next":null}}`))
	}))
	defer server.Close()

	result := testSearcher(server).Search(context.Background(), api.DuplicateSubject{
		Identity: api.ExternalIdentity{TMDBID: 1399, Category: api.CanonicalCategoryTV},
	})
	if result.Disposition() != dupe.DispositionResolved || len(result.Entries()) != 2 || pages != 2 {
		t.Fatalf("disposition=%v entries=%d pages=%d", result.Disposition(), len(result.Entries()), pages)
	}
	if entry := result.Entries()[1]; entry.Season != 2 || !entry.Pack {
		t.Fatalf("season pack entry = %#v", entry)
	}
	if search := result.SearchEvidence(); !search.Complete || search.Pages != 2 {
		t.Fatalf("search evidence = %#v", search)
	}
}

func TestDuplicateSearchRejectsNextLinkOnAnotherHost(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":[],"meta":{"count":0,"per_page":50,"has_more":true,"next_cursor":"abc"},"links":{"next":"https://evil.example/api/v1/torrents?cursor=abc"}}`))
	}))
	defer server.Close()

	result := testSearcher(server).Search(context.Background(), api.DuplicateSubject{
		Identity: api.ExternalIdentity{IMDBID: 89881, Category: api.CanonicalCategoryMovie},
	})
	if search := result.SearchEvidence(); search.Complete {
		t.Fatalf("search completed through a foreign next link: %#v", search)
	}
}

func TestDuplicateSearchFallsBackToTitleQuery(t *testing.T) {
	var gotQuery string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		_, _ = w.Write([]byte(`{"data":[],"meta":{"count":0,"per_page":50,"has_more":false,"next_cursor":null},"links":{"next":null}}`))
	}))
	defer server.Close()

	result := testSearcher(server).Search(context.Background(), api.DuplicateSubject{
		Release: api.ReleaseInfo{Title: "Ran"},
	})
	if result.Disposition() != dupe.DispositionResolved {
		t.Fatalf("disposition=%v code=%q", result.Disposition(), result.Code())
	}
	if gotQuery != "categories%5B%5D=4&categories%5B%5D=3&per_page=50&q=Ran" {
		t.Fatalf("query = %q", gotQuery)
	}
	if result.SearchEvidence().WorkScope != dupe.WorkScopeTitle {
		t.Fatalf("work scope = %q", result.SearchEvidence().WorkScope)
	}
}

func TestDuplicateSearchFailures(t *testing.T) {
	t.Run("missing key", func(t *testing.T) {
		searcher := &dupeSearcher{cfg: config.Config{}, apiURL: "http://example.invalid"}
		result := searcher.Search(context.Background(), api.DuplicateSubject{Identity: api.ExternalIdentity{IMDBID: 1}})
		if result.Disposition() != dupe.DispositionNotRun || result.Code() != dupe.NotRunMissingCredentials {
			t.Fatalf("disposition=%v code=%q", result.Disposition(), result.Code())
		}
	})
	for name, status := range map[string]int{"invalid key": http.StatusUnauthorized, "rate limited": http.StatusTooManyRequests} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/problem+json")
				w.WriteHeader(status)
				_, _ = w.Write([]byte(`{"title":"Chave inválida","status":401,"detail":"Chave de API inválida."}`))
			}))
			defer server.Close()
			result := testSearcher(server).Search(context.Background(), api.DuplicateSubject{Identity: api.ExternalIdentity{IMDBID: 1}})
			want := dupe.FailureResponseStatus
			if status == http.StatusUnauthorized {
				want = dupe.FailureAuthentication
			}
			if result.Disposition() != dupe.DispositionFailed || result.Code() != want {
				t.Fatalf("disposition=%v code=%q", result.Disposition(), result.Code())
			}
		})
	}
}

func testSearcher(server *httptest.Server) *dupeSearcher {
	return &dupeSearcher{
		cfg: config.Config{Trackers: config.TrackersConfig{Trackers: map[string]config.TrackerConfig{
			"ASC": {APIKey: "secret"},
		}}},
		http:     server.Client(),
		apiURL:   server.URL + "/api/v1",
		maxPages: dupeMaxPages,
	}
}
