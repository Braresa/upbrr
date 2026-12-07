// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package asc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/autobrr/upbrr/internal/config"
	"github.com/autobrr/upbrr/internal/providerid"
	"github.com/autobrr/upbrr/internal/trackers/dupe"
	"github.com/autobrr/upbrr/pkg/api"
)

const (
	dupePageSize = 50
	dupeMaxPages = 4
)

type dupeSearcher struct {
	cfg      config.Config
	http     *http.Client
	logger   api.Logger
	apiURL   string
	maxPages int
}

func newDuplicateAdapter(deps dupe.Dependencies) dupe.Adapter {
	return &dupeSearcher{
		cfg:      deps.BoundConfig(),
		http:     deps.HTTPClient(),
		logger:   deps.Logger(),
		apiURL:   apiURL,
		maxPages: deps.MaxPages(dupeMaxPages),
	}
}

type searchItem struct {
	ID         json.Number `json:"id"`
	Title      string      `json:"title"`
	Category   string      `json:"category"`
	Resolution string      `json:"resolution"`
	Source     string      `json:"source"`
	Languages  []string    `json:"languages"`
	Subtitles  []string    `json:"subtitles"`
	Audio      string      `json:"audio"`
	Size       int64       `json:"size"`
	NumFiles   int         `json:"num_files"`
	Season     *int        `json:"season"`
	Episode    *int        `json:"episode"`
	Freeleech  bool        `json:"freeleech"`
	Internal   bool        `json:"internal"`
	DetailsURL string      `json:"details_url"`
}

type searchPage struct {
	Data []searchItem `json:"data"`
	Meta struct {
		HasMore bool `json:"has_more"`
	} `json:"meta"`
	Links struct {
		Next *string `json:"next"`
	} `json:"links"`
}

// Search queries GET /api/v1/torrents by IMDb, then TMDB, then title, limited
// to Filmes and Séries. It never reads download_url, which would count as a
// download against the account's limit.
func (s *dupeSearcher) Search(ctx context.Context, meta api.DuplicateSubject) dupe.AdapterResult {
	key := apiKeyFromConfig(s.cfg)
	if key == "" {
		return dupe.NotRun(dupe.NotRunMissingCredentials, "missing api_key for tracker", nil)
	}
	params, scope, ok := searchParams(meta)
	if !ok {
		return dupe.NotRun(dupe.NotRunMissingMetadata, "missing imdb, tmdb or title for ASC dupe search", nil)
	}
	next := s.apiURL + "/torrents?" + params.Encode()
	maxPages := s.maxPages
	if maxPages <= 0 {
		maxPages = dupeMaxPages
	}

	var entries []api.DupeEntry
	complete := false
	pages := 0
	var warnings []string
	for pages < maxPages {
		page, code, err := s.fetch(ctx, next, key)
		if code != "" {
			return dupe.Failed(code, "ASC search failed", err)
		}
		pages++
		for _, item := range page.Data {
			entries = append(entries, item.entry())
		}
		if !page.Meta.HasMore || page.Links.Next == nil || strings.TrimSpace(*page.Links.Next) == "" {
			complete = true
			break
		}
		if !s.sameAPIHost(*page.Links.Next) {
			warnings = append(warnings, "ASC search returned a next page outside the API host")
			break
		}
		next = *page.Links.Next
	}
	if !complete && len(warnings) == 0 {
		warnings = append(warnings, "ASC search reached the page limit")
	}
	return dupe.ResolvedWithSearch(entries, warnings, dupe.SearchEvidence{
		Complete:  complete,
		WorkScope: scope,
		Pages:     pages,
		Scope:     "dupe_preflight",
		Warnings:  warnings,
	})
}

func searchParams(meta api.DuplicateSubject) (url.Values, dupe.WorkScope, bool) {
	params := url.Values{"per_page": {strconv.Itoa(dupePageSize)}}
	switch meta.Identity.Category {
	case api.CanonicalCategoryMovie:
		params.Add("categories[]", strconv.Itoa(categoryMovies))
	case api.CanonicalCategoryTV:
		params.Add("categories[]", strconv.Itoa(categorySeries))
	case api.CanonicalCategoryUnknown:
		params.Add("categories[]", strconv.Itoa(categoryMovies))
		params.Add("categories[]", strconv.Itoa(categorySeries))
	default:
		params.Add("categories[]", strconv.Itoa(categoryMovies))
		params.Add("categories[]", strconv.Itoa(categorySeries))
	}
	switch {
	case meta.Identity.IMDBID != 0:
		params.Set("imdb", providerid.IMDb(meta.Identity.IMDBID).Prefixed())
		return params, dupe.WorkScopeProviderID, true
	case meta.Identity.TMDBID != 0:
		params.Set("tmdb", strconv.Itoa(meta.Identity.TMDBID))
		return params, dupe.WorkScopeProviderID, true
	}
	title := strings.TrimSpace(meta.Release.Title)
	if title == "" {
		return nil, dupe.WorkScopeUnknown, false
	}
	params.Set("q", title)
	return params, dupe.WorkScopeTitle, true
}

func (s *dupeSearcher) fetch(ctx context.Context, endpoint, key string) (searchPage, string, error) {
	status, body, err := getJSON(ctx, s.http, endpoint, key)
	if err != nil {
		return searchPage{}, dupe.FailureRequest, err
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return searchPage{}, dupe.FailureAuthentication, problemError(status, body)
	}
	if status < http.StatusOK || status >= http.StatusMultipleChoices {
		return searchPage{}, dupe.FailureResponseStatus, problemError(status, body)
	}
	var page searchPage
	if err := json.Unmarshal(body, &page); err != nil {
		return searchPage{}, dupe.FailureResponseParse, fmt.Errorf("decode ASC search: %w", err)
	}
	if page.Data == nil {
		return searchPage{}, dupe.FailureResponseParse, errors.New("ASC search response has no data array")
	}
	return page, "", nil
}

func (s *dupeSearcher) sameAPIHost(next string) bool {
	want, err := url.Parse(s.apiURL)
	if err != nil {
		return false
	}
	got, err := url.Parse(next)
	if err != nil {
		return false
	}
	return got.Scheme == want.Scheme && got.Host == want.Host && strings.HasPrefix(got.Path, want.Path+"/")
}

func problemError(status int, body []byte) error {
	if p, ok := parseProblem(body); ok {
		return fmt.Errorf("ASC API status %d: %s", status, p.message())
	}
	return fmt.Errorf("ASC API status %d", status)
}

func (item searchItem) entry() api.DupeEntry {
	id := item.ID.String()
	entry := api.DupeEntry{
		ID:        id,
		Name:      strings.TrimSpace(item.Title),
		Category:  item.Category,
		Type:      dupeType(item.Source),
		Res:       strings.TrimSpace(item.Resolution),
		Source:    strings.TrimSpace(item.Source),
		FileCount: item.NumFiles,
		Link:      strings.TrimSpace(item.DetailsURL),
		Attributes: map[string]string{
			"audio":     item.Audio,
			"languages": strings.Join(item.Languages, ", "),
			"subtitles": strings.Join(item.Subtitles, ", "),
			"freeleech": strconv.FormatBool(item.Freeleech),
			"internal":  strconv.FormatBool(item.Internal),
		},
	}
	if entry.Link == "" && id != "" {
		entry.Link = baseURL + "/torrents/" + id
	}
	if item.Size > 0 {
		entry.SizeKnown, entry.SizeBytes = true, item.Size
	}
	if item.Season != nil {
		entry.Season = *item.Season
		entry.Pack = item.Episode == nil
	}
	if item.Episode != nil {
		entry.Episode = *item.Episode
	}
	return entry
}

// dupeType maps the API "source" label to upbrr's release type vocabulary.
func dupeType(source string) string {
	switch strings.ToUpper(strings.TrimSpace(source)) {
	case "WEB-DL":
		return "WEBDL"
	case "WEBRIP":
		return "WEBRIP"
	case "ENCODE", "BRRIP", "DVDRIP":
		return "ENCODE"
	case "REMUX":
		return "REMUX"
	case "FULL DISC":
		return "DISC"
	case "HDTV", "SDTV":
		return "HDTV"
	}
	return ""
}
