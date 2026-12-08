// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package asc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/autobrr/go-torrent/metainfo"

	"github.com/autobrr/upbrr/internal/httpclient"
	"github.com/autobrr/upbrr/internal/metadata/metautil"
	"github.com/autobrr/upbrr/internal/providerid"
	"github.com/autobrr/upbrr/internal/trackers"
	"github.com/autobrr/upbrr/internal/trackers/impl/commonhttp"
	"github.com/autobrr/upbrr/internal/trackers/impl/standalone"
	"github.com/autobrr/upbrr/internal/trackers/submission"
	"github.com/autobrr/upbrr/pkg/api"
)

const (
	minScreenshots = 2
	maxScreenshots = 6
	maxCoverBytes  = 50 << 20
	tmdbImageBase  = "https://image.tmdb.org/t/p/original"
)

type uploadOptions struct {
	mediaInfo       string
	bdInfo          string
	anonymous       bool
	personalRelease bool
}

type uploadResult struct {
	id  string
	url string
}

// uploadFields builds the form fields of POST /api/v1/torrents. The API rejects
// unknown fields, so only names it accepted on 2026-12-07 are used.
func uploadFields(meta api.UploadSubject, options uploadOptions) (map[string][]string, error) {
	category, err := categoryID(meta)
	if err != nil {
		return nil, err
	}
	year := meta.Release.Year
	if year == 0 && meta.ProviderMetadata.TMDB != nil {
		year = meta.ProviderMetadata.TMDB.Year
	}
	year = trackers.PreferredYear(meta, year)
	if year == 0 {
		return nil, errors.New("trackers: ASC requires the release year")
	}
	if meta.Identity.IMDBID == 0 {
		return nil, errors.New("trackers: ASC requires an IMDb id")
	}
	mediaInfo := strings.TrimSpace(options.mediaInfo)
	if mediaInfo == "" {
		return nil, errors.New("trackers: ASC requires the MediaInfo text")
	}
	attributes, err := attributeIDs(meta)
	if err != nil {
		return nil, err
	}
	fields := map[string][]string{
		"category_id":      {strconv.Itoa(category)},
		"year":             {strconv.Itoa(year)},
		"imdb_id":          {providerid.IMDb(meta.Identity.IMDBID).Prefixed()},
		"mediainfo":        {mediaInfo},
		"anonymous":        {boolField(options.anonymous)},
		"personal_release": {boolField(options.personalRelease)},
		"attribute_ids[]":  intStrings(attributes),
	}
	if bdInfo := strings.TrimSpace(options.bdInfo); bdInfo != "" {
		fields["bdinfo"] = []string{bdInfo}
	}
	return fields, nil
}

func categoryID(meta api.UploadSubject) (int, error) {
	switch meta.Identity.Category {
	case api.CanonicalCategoryMovie:
		return categoryMovies, nil
	case api.CanonicalCategoryTV:
		return categorySeries, nil
	case api.CanonicalCategoryUnknown:
	}
	return 0, errors.New("trackers: ASC supports only movies and series")
}

// uploadFiles attaches the .torrent, the local screenshots and the cover.
func uploadFiles(torrentPath string, screenshots []string, cover *commonhttp.FileField) []commonhttp.FileField {
	files := make([]commonhttp.FileField, 0, len(screenshots)+2)
	files = append(files, commonhttp.FileField{FieldName: "torrent", Path: torrentPath})
	for _, shot := range screenshots {
		files = append(files, commonhttp.FileField{FieldName: "screenshots[]", Path: shot})
	}
	if cover != nil {
		files = append(files, *cover)
	}
	return files
}

// screenshotPaths returns up to six local screenshots, skipping menu images.
func screenshotPaths(assets trackers.DescriptionAssets) []string {
	var paths []string
	for _, image := range assets.Screenshots {
		local := strings.TrimSpace(image.Path)
		if local == "" || image.Purpose == api.ScreenshotPurposeMenu || containsString(paths, local) {
			continue
		}
		paths = append(paths, local)
		if len(paths) == maxScreenshots {
			break
		}
	}
	return paths
}

// fetchCover downloads the TMDB poster that is sent as the cover image.
func fetchCover(ctx context.Context, client *http.Client, meta api.UploadSubject) (*commonhttp.FileField, error) {
	if meta.ProviderMetadata.TMDB == nil {
		return nil, nil
	}
	poster := strings.TrimSpace(metautil.FirstNonEmptyTrimmed(meta.ProviderMetadata.TMDB.Poster, meta.ProviderMetadata.TMDB.TMDBPosterPath))
	if poster == "" {
		return nil, nil
	}
	if strings.HasPrefix(poster, "/") {
		poster = tmdbImageBase + poster
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, poster, nil)
	if err != nil {
		return nil, fmt.Errorf("trackers: ASC cover request: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("trackers: ASC cover download: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("trackers: ASC cover download status %d", resp.StatusCode)
	}
	content, err := io.ReadAll(io.LimitReader(resp.Body, maxCoverBytes+1))
	if err != nil || len(content) == 0 || len(content) > maxCoverBytes {
		return nil, errors.New("trackers: ASC cover download returned no usable image")
	}
	name := req.URL.Path[strings.LastIndex(req.URL.Path, "/")+1:]
	if name == "" {
		name = "cover.jpg"
	}
	return &commonhttp.FileField{
		FieldName: "cover",
		FileName:  name,
		Content:   content,
	}, nil
}

// submitUpload posts the multipart body and reads the created torrent id.
func submitUpload(ctx context.Context, client *http.Client, endpoint, key string, body []byte, contentType string) (uploadResult, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return uploadResult{}, submission.NewError(submission.NotSent, fmt.Errorf("trackers: ASC request build: %w", err))
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	result, err := commonhttp.ExecuteUpload(client, req, commonhttp.UploadExecutionOptions{Tracker: sourceFlag})
	if err != nil && !result.BodyComplete {
		return uploadResult{}, fmt.Errorf("trackers: ASC execute upload: %w", err)
	}
	if !result.Success {
		// The preview is bounded; the problem document is read from the raw body.
		var failure error = commonhttp.UploadHTTPError(sourceFlag, result.StatusCode, result.Preview)
		if p, ok := parseProblem(result.ProtocolBody); ok {
			failure = fmt.Errorf("trackers: ASC %s", p.message())
		}
		// A 4xx answer means the API refused the request: no torrent was created.
		if result.StatusCode >= http.StatusBadRequest && result.StatusCode < http.StatusInternalServerError {
			return uploadResult{}, submission.NewError(submission.Rejected, failure)
		}
		return uploadResult{}, failure
	}
	id, link := createdTorrent(result.Body)
	if id == "" {
		return uploadResult{}, fmt.Errorf("trackers: ASC accepted the upload but returned no torrent id: %s",
			commonhttp.RedactErrorDetail(string(result.Preview)))
	}
	if link == "" {
		link = baseURL + "/torrents/" + id
	}
	return uploadResult{id: id, url: link}, nil
}

// createdTorrent reads the id and link from {"data":{...}} or a top-level object.
// The success format was not documented when this was written.
func createdTorrent(body []byte) (string, string) {
	var decoded struct {
		Data *struct {
			ID         any    `json:"id"`
			DetailsURL string `json:"details_url"`
		} `json:"data"`
		ID         any    `json:"id"`
		DetailsURL string `json:"details_url"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		return "", ""
	}
	if decoded.Data != nil {
		if id := commonhttp.PositiveTorrentID(decoded.Data.ID); id != "" {
			return id, strings.TrimSpace(decoded.Data.DetailsURL)
		}
	}
	return commonhttp.PositiveTorrentID(decoded.ID), strings.TrimSpace(decoded.DetailsURL)
}

func prepareUpload(ctx context.Context, req trackers.PreparationInput) (trackers.PreparedOperation, error) {
	if err := standalone.ValidatePreparation(ctx, req, validationPolicy()); err != nil {
		return trackers.PreparedOperation{}, fmt.Errorf("trackers: validate preparation: %w", err)
	}
	key := strings.TrimSpace(req.TrackerConfig.APIKey)
	if key == "" {
		return trackers.PreparedOperation{}, errors.New("trackers: ASC missing api_key")
	}
	torrentPath, err := trackers.PreparedUploadTorrentPath(req.Meta)
	if err != nil {
		return trackers.PreparedOperation{}, fmt.Errorf("trackers: %w", err)
	}
	releaseName, err := req.ReviewedUploadName()
	if err != nil {
		return trackers.PreparedOperation{}, fmt.Errorf("trackers: ASC release name: %w", err)
	}
	assets, err := trackers.PreparedDescriptionAssets(req.Assets)
	if err != nil {
		trackers.LogDescriptionAssetResolutionFailure(req.Logger, req.Tracker, err)
		assets = trackers.DescriptionAssets{}
	}
	shots := screenshotPaths(assets)
	options := uploadOptions{
		mediaInfo:       metautil.FirstNonEmptyTrimmed(trackers.ReadDVDVOBMediaInfo(req.Meta), commonhttp.ReadOptionalFile(req.Meta.MediaInfoTextPath)),
		anonymous:       req.TrackerConfig.Anon,
		personalRelease: req.Meta.PersonalRelease,
	}
	if strings.EqualFold(strings.TrimSpace(req.Meta.DiscType), "BDMV") {
		options.bdInfo, _ = trackers.ReadBDInfo(req.Runtime.DBPath, req.Meta)
	}
	fields, fieldErr := uploadFields(req.Meta, options)
	var blocked string
	switch {
	case fieldErr != nil:
		blocked = fieldErr.Error()
	case len(shots) < minScreenshots:
		blocked = fmt.Sprintf("ASC requires at least %d screenshots (rule 15.2.24)", minScreenshots)
	default:
		blocked = torrentNameMismatch(torrentPath, releaseName)
	}
	preview := buildUploadPreview(releaseName, fields, torrentPath, shots, blocked)
	if req.Intent != trackers.PreparationIntentUpload {
		return trackers.NewPreparedOperation(preview, nil, nil), nil
	}
	if blocked != "" {
		return trackers.PreparedOperation{}, fmt.Errorf("trackers: %s", blocked)
	}

	announceURL := strings.TrimSpace(req.TrackerConfig.AnnounceURL)
	artifactPath, _ := trackers.ResolveTrackerTorrentArtifactPath(req.Meta, req.Runtime.DBPath, sourceFlag)
	client := httpclient.New(httpclient.DefaultTimeout)
	return trackers.NewPreparedOperation(preview, func(submitCtx context.Context) (api.UploadSummary, error) {
		cover, coverErr := fetchCover(submitCtx, client, req.Meta)
		if coverErr != nil && req.Logger != nil {
			req.Logger.Warnf("trackers: ASC sending without cover: %v", coverErr)
		}
		body, contentType, buildErr := commonhttp.BuildMultipartPayloadMulti(fields, uploadFiles(torrentPath, shots, cover))
		if buildErr != nil {
			return api.UploadSummary{}, submission.NewError(submission.NotSent, fmt.Errorf("trackers: ASC payload: %w", buildErr))
		}
		result, submitErr := submitUpload(submitCtx, client, apiURL+"/torrents", key, body, contentType)
		if submitErr != nil {
			return api.UploadSummary{}, submitErr
		}
		registeredPath := ""
		if announceURL != "" && artifactPath != "" {
			registeredPath = trackers.PersistReconstructedRegisteredTorrent(
				req.Logger, sourceFlag, torrentPath, artifactPath, announceURL, torrentSource, result.url,
			)
		}
		return api.UploadSummary{
			Uploaded: 1,
			UploadedTorrents: []api.UploadedTorrent{{
				Tracker:     sourceFlag,
				TorrentID:   result.id,
				TorrentURL:  result.url,
				TorrentPath: registeredPath,
			}},
		}, nil
	}, nil), nil
}

func buildUploadPreview(releaseName string, fields map[string][]string, torrentPath string, shots []string, blocked string) api.TrackerDryRunEntry {
	payload := make(map[string]string, len(fields))
	for name, values := range fields {
		payload[name] = strings.Join(values, ",")
	}
	files := make([]api.TrackerDryRunFile, 0, len(shots)+1)
	files = append(files, api.TrackerDryRunFile{
		Field:   "torrent",
		Path:    torrentPath,
		Present: strings.TrimSpace(torrentPath) != "",
	})
	for _, shot := range shots {
		files = append(files, api.TrackerDryRunFile{
			Field:   "screenshots[]",
			Path:    shot,
			Present: true,
		})
	}
	return standalone.BuildPreview(standalone.PreviewSpec{
		Tracker:       sourceFlag,
		BlockedReason: blocked,
		ReleaseName:   releaseName,
		Endpoint:      apiURL + "/torrents",
		Payload:       payload,
		Files:         files,
	})
}

// torrentNameMismatch reports when the file (or folder) inside the .torrent
// is not named after the release: the site reads the name from it and refuses
// the upload otherwise (section 16). Episode files inside a folder are not
// checked. With rename_torrent_content the .torrent already carries the name.
func torrentNameMismatch(torrentPath string, releaseName string) string {
	if strings.TrimSpace(torrentPath) == "" || strings.TrimSpace(releaseName) == "" {
		return ""
	}
	torrent, err := metainfo.LoadFromFile(torrentPath)
	if err != nil {
		return ""
	}
	info, err := torrent.UnmarshalInfo()
	if err != nil {
		return ""
	}
	base := info.BestName()
	name := base
	if ext := filepath.Ext(base); videoExtensions[strings.ToLower(ext)] {
		name = strings.TrimSuffix(base, ext)
	}
	if strings.EqualFold(name, releaseName) {
		return ""
	}
	return fmt.Sprintf("ASC reads the release name from the torrent: name the content %q instead of %q "+
		"(enable rename_torrent_content for ASC, or rename the file and prepare it again)", releaseName, base)
}

var videoExtensions = map[string]bool{
	".mkv":  true,
	".mp4":  true,
	".avi":  true,
	".ts":   true,
	".m2ts": true,
	".iso":  true,
}

func boolField(value bool) string {
	if value {
		return "1"
	}
	return "0"
}

func intStrings(values []int) []string {
	out := make([]string, len(values))
	for i, value := range values {
		out[i] = strconv.Itoa(value)
	}
	return out
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
