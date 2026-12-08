// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package asc

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/autobrr/upbrr/internal/config"
)

const (
	baseURL    = "https://amigos-share.club"
	apiURL     = baseURL + "/api/v1"
	sourceFlag = "ASC"
	// torrentSource is the info source the site writes into registered
	// torrents; using it keeps the local info hash equal to the site one.
	torrentSource = "amigos-share.club"
	userAgent     = "upbrr"

	categoryMovies = 4
	categorySeries = 3

	maxResponseBytes = 4 << 20
)

// apiKeyFromConfig returns the ASC API key. The site issues one key per
// account (Configurações → Integrações), shared with Prowlarr and Jackett.
func apiKeyFromConfig(cfg config.Config) string {
	for name, entry := range cfg.Trackers.Trackers {
		if strings.EqualFold(strings.TrimSpace(name), sourceFlag) {
			return strings.TrimSpace(entry.APIKey)
		}
	}
	return ""
}

// problem is the RFC 9457 body the ASC API returns for errors.
type problem struct {
	Type   string              `json:"type"`
	Title  string              `json:"title"`
	Status int                 `json:"status"`
	Detail string              `json:"detail"`
	Errors map[string][]string `json:"errors"`
}

// message renders the problem in the site's own words, field errors included.
func (p problem) message() string {
	parts := []string{strings.TrimSpace(firstNonEmpty(p.Detail, p.Title))}
	for field, messages := range p.Errors {
		for _, message := range messages {
			parts = append(parts, field+": "+strings.TrimSpace(message))
		}
	}
	return strings.Join(nonEmpty(parts), "; ")
}

func parseProblem(body []byte) (problem, bool) {
	var decoded problem
	if err := json.Unmarshal(body, &decoded); err != nil || (decoded.Detail == "" && decoded.Title == "" && len(decoded.Errors) == 0) {
		return problem{}, false
	}
	return decoded, true
}

// getJSON performs an authenticated GET and returns the bounded body.
func getJSON(ctx context.Context, client *http.Client, endpoint, key string) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return 0, nil, fmt.Errorf("build ASC request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("request ASC API: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return resp.StatusCode, nil, fmt.Errorf("read ASC API response: %w", err)
	}
	if len(body) > maxResponseBytes {
		return resp.StatusCode, nil, fmt.Errorf("ASC API response exceeds %d bytes", maxResponseBytes)
	}
	return resp.StatusCode, body, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func nonEmpty(values []string) []string {
	out := values[:0]
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			out = append(out, value)
		}
	}
	return out
}
