// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package asc

import (
	"github.com/autobrr/upbrr/internal/trackers"
	authcontract "github.com/autobrr/upbrr/internal/trackers/auth/contract"
	"github.com/autobrr/upbrr/internal/trackers/impl/standalone"
	"github.com/autobrr/upbrr/pkg/api"
)

// Profile returns the ASC tracker backed by the site's API v1: search and
// upload with the account's API key, no browser session.
func Profile() standalone.Profile {
	return standalone.Profile{
		ConnectionProbe:         trackers.ConnectionProbe{Test: testConnection, DraftConfig: trackers.APIKeyProbeConfig},
		Name:                    sourceFlag,
		BaseURL:                 baseURL,
		DescriptionGroup:        "asc",
		UploadContentMode:       trackers.UploadContentModeScreenshots,
		LocalizedMetadataLocale: "pt-BR",
		AuthCapability:          authcontract.APIKeyCapability(sourceFlag),
		PrepareUpload:           prepareUpload,
		ValidationPolicy:        validationPolicy(),
		ReleaseNamePolicy:       namePolicy(),
		NewDuplicateAdapter:     newDuplicateAdapter,
		BannedGroups:            bannedGroups,
		MetadataPolicy: &trackers.TrackerMetadataPolicy{Requirements: []trackers.MetadataRequirement{{
			Scope:       trackers.MetadataScopeAny,
			AnyOf:       []trackers.MetadataField{trackers.MetadataFieldGenres},
			Disposition: api.RuleDispositionStrict,
		}}},
		UploadArtifactPolicy:  &trackers.UploadArtifactPolicy{Source: torrentSource, RequireAnnounce: true},
		AudioPolicy:           &trackers.AudioPolicy{AllowBloat: true},
		TorrentIdentityPolicy: &trackers.TorrentIdentityPolicy{TrackerURLPatterns: []string{"amigos-share.club"}},
	}
}

// New returns a fresh ASC definition from its tracker-local profile.
func New() *standalone.Definition { return standalone.MustNew(Profile()) }
