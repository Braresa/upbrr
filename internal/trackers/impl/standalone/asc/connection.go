// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package asc

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/autobrr/upbrr/internal/connectiontest"
	"github.com/autobrr/upbrr/internal/trackers"
	"github.com/autobrr/upbrr/pkg/api"
)

type meResponse struct {
	Data *struct {
		Key struct {
			Abilities []string `json:"abilities"`
		} `json:"key"`
	} `json:"data"`
}

func testConnection(ctx context.Context, input trackers.ConnectionProbeInput, client *http.Client) api.ConnectionTestResult {
	return testConnectionAt(ctx, input, client, apiURL)
}

// testConnectionAt reads GET /api/v1/me, which costs no search or download,
// and requires the key to allow both searching and uploading.
func testConnectionAt(ctx context.Context, input trackers.ConnectionProbeInput, client *http.Client, base string) api.ConnectionTestResult {
	key := strings.TrimSpace(input.Config.APIKey)
	if !connectiontest.CredentialPresent(key) {
		return api.ConnectionTestResult{Code: "missing_configuration", Message: "Enter the ASC API key (Configurações → Integrações) before testing."}
	}
	body, failure := connectiontest.Request(ctx, client, http.MethodGet, base+"/me", nil, http.Header{
		"Authorization": {"Bearer " + key},
		"Accept":        {"application/json"},
	})
	if failure.Code != "" {
		return failure
	}
	var me meResponse
	if err := json.Unmarshal(body, &me); err != nil || me.Data == nil {
		return connectiontest.UnexpectedResponse()
	}
	abilities := me.Data.Key.Abilities
	if !slices.Contains(abilities, "torrents:search") || !slices.Contains(abilities, "torrents:upload") {
		return api.ConnectionTestResult{
			Code:    "access_denied",
			Message: "The ASC API key works but cannot search and upload. Check the account requirements in Configurações → Integrações.",
		}
	}
	return api.ConnectionTestResult{
		Code:    "success",
		Message: "The ASC API accepted the key, which can search and upload.",
	}
}
