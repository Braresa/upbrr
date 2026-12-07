// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package asc

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/autobrr/upbrr/internal/config"
	"github.com/autobrr/upbrr/internal/trackers"
)

const meFixture = `{"data":{"id":1,"name":"user","key":{"integration":"indexer","abilities":[%s]},"limits":{"searches":[{"per":"minute","limit":30,"remaining":26,"reset_in":53}],"downloads":[{"per":"minute","limit":30,"remaining":30,"reset_in":0}]}}}`

func TestConnectionTestReadsMeAndRequiresUploadAbility(t *testing.T) {
	cases := map[string]struct {
		abilities string
		code      string
	}{
		"search and upload": {`"torrents:search","torrents:download","torrents:upload"`, "success"},
		"search only":       {`"torrents:search","torrents:download"`, "access_denied"},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			var gotPath, gotAuth string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath, gotAuth = r.URL.Path, r.Header.Get("Authorization")
				_, _ = w.Write([]byte(strings.Replace(meFixture, "%s", test.abilities, 1)))
			}))
			defer server.Close()

			result := testConnectionAt(context.Background(), trackers.ConnectionProbeInput{Config: config.TrackerConfig{APIKey: "secret"}}, server.Client(), server.URL+"/api/v1")
			if gotPath != "/api/v1/me" || gotAuth != "Bearer secret" {
				t.Fatalf("path=%q auth=%q", gotPath, gotAuth)
			}
			if result.Code != test.code {
				t.Fatalf("code=%q message=%q", result.Code, result.Message)
			}
			if strings.Contains(result.Message, "secret") {
				t.Fatalf("message leaks the key: %q", result.Message)
			}
		})
	}
}

func TestConnectionTestWithoutKeyMakesNoRequest(t *testing.T) {
	result := testConnectionAt(context.Background(), trackers.ConnectionProbeInput{}, http.DefaultClient, "http://example.invalid/api/v1")
	if result.Code != "missing_configuration" {
		t.Fatalf("code=%q", result.Code)
	}
}

func TestConnectionTestRejectsUnexpectedBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(``))
	}))
	defer server.Close()
	result := testConnectionAt(context.Background(), trackers.ConnectionProbeInput{Config: config.TrackerConfig{APIKey: "secret"}}, server.Client(), server.URL+"/api/v1")
	if result.Code == "success" {
		t.Fatalf("empty body accepted: %#v", result)
	}
}
