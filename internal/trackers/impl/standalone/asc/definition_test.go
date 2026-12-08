// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package asc

import (
	"testing"

	"github.com/autobrr/upbrr/internal/trackers"
)

func TestNewBuildsTheAPIDefinition(t *testing.T) {
	definition := New()
	if definition.Name() != "ASC" {
		t.Fatalf("name = %q", definition.Name())
	}
	if definition.ReleaseNamePolicy().ID != "standalone/asc/v5" {
		t.Fatalf("name policy = %q", definition.ReleaseNamePolicy().ID)
	}
}

// The site rewrites the info source to its domain; uploading with the same
// value keeps the local torrent's info hash equal to the registered one.
func TestTorrentSourceMatchesTheSiteRegisteredTorrent(t *testing.T) {
	provider, ok := any(New()).(interface {
		UploadArtifactPolicy() *trackers.UploadArtifactPolicy
	})
	if !ok {
		t.Fatal("definition has no upload artifact policy")
	}
	if policy := provider.UploadArtifactPolicy(); policy == nil || policy.Source != "amigos-share.club" {
		t.Fatalf("policy = %#v", policy)
	}
	if torrentSource != "amigos-share.club" {
		t.Fatalf("reconstruction source = %q", torrentSource)
	}
}
