// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package asc

import (
	"slices"
	"testing"

	"github.com/autobrr/upbrr/pkg/api"
)

func TestAttributeIDsForDualAudioUHDRemux(t *testing.T) {
	meta := api.UploadSubject{
		Type:              "REMUX",
		Container:         "mkv",
		VideoCodec:        "HEVC",
		HDR:               "DV HDR",
		Audio:             "DTS-HD MA 5.1",
		AudioLanguages:    []string{"Portuguese", "Japanese"},
		SubtitleLanguages: []string{"Portuguese", "English"},
		ProviderMetadata:  api.SourceScopedMetadata{TMDB: &api.TMDBMetadata{GenreIDs: "28,18,10752"}},
	}

	got, err := attributeIDs(meta)
	if err != nil {
		t.Fatalf("attributeIDs: %v", err)
	}
	want := []int{
		205, 231, 210, // Ação, Drama, Guerra
		28, 31, // Idioma: Português (Brasil), Japonês
		534, 528, // Legenda: Português (Brasil), Inglês
		253, // REMUX
		92,  // MKV
		185, // H265
		260, // Dolby Vision
		261, // HDR10
		159, // DTS-HD-MA
	}
	if !slices.Equal(got, want) {
		t.Fatalf("attributeIDs = %v, want %v", got, want)
	}
}

func TestAttributeIDsForWebDLWithAtmosAndNoSubtitles(t *testing.T) {
	meta := api.UploadSubject{
		Type:             "WEBDL",
		Container:        "mkv",
		VideoCodec:       "H.264",
		Audio:            "DD+ 5.1 Atmos",
		AudioLanguages:   []string{"English", "Klingon"},
		ProviderMetadata: api.SourceScopedMetadata{TMDB: &api.TMDBMetadata{GenreIDs: "10765"}},
	}

	got, err := attributeIDs(meta)
	if err != nil {
		t.Fatalf("attributeIDs: %v", err)
	}
	want := []int{
		236, 234, // Sci-Fi & Fantasy (TV) → Ficção Científica, Fantasia
		27, 29, // Inglês, Outros
		540, // Sem legenda
		59,  // WEB-DL
		92,  // MKV
		184, // H264
		161, // E-AC-3
		264, // Dolby Atmos
	}
	if !slices.Equal(got, want) {
		t.Fatalf("attributeIDs = %v, want %v", got, want)
	}
}

func TestAttributeIDsEncodeUsesEncoderCodecFamily(t *testing.T) {
	meta := api.UploadSubject{
		Type:             "ENCODE",
		Container:        "mkv",
		VideoCodec:       "HEVC",
		VideoEncode:      "x265",
		Audio:            "TrueHD 7.1 Atmos",
		AudioLanguages:   []string{"Portuguese"},
		Anime:            true,
		ProviderMetadata: api.SourceScopedMetadata{TMDB: &api.TMDBMetadata{GenreIDs: "16"}},
	}

	got, err := attributeIDs(meta)
	if err != nil {
		t.Fatalf("attributeIDs: %v", err)
	}
	want := []int{225, 272, 28, 540, 255, 92, 185, 164, 264} // Animação, Anime, …
	if !slices.Equal(got, want) {
		t.Fatalf("attributeIDs = %v, want %v", got, want)
	}
}

func TestAttributeIDsRejectsMissingRequiredValues(t *testing.T) {
	cases := map[string]api.UploadSubject{
		"no genres": {
			Type:           "REMUX",
			Container:      "mkv",
			VideoCodec:     "AVC",
			Audio:          "DTS 5.1",
			AudioLanguages: []string{"English"},
		},
		"no type": withGenre(api.UploadSubject{
			Container:      "mkv",
			VideoCodec:     "AVC",
			Audio:          "DTS 5.1",
			AudioLanguages: []string{"English"},
		}),
		"no audio": withGenre(api.UploadSubject{
			Type:           "REMUX",
			Container:      "mkv",
			VideoCodec:     "AVC",
			AudioLanguages: []string{"English"},
		}),
		"no codec": withGenre(api.UploadSubject{
			Type:           "REMUX",
			Container:      "mkv",
			Audio:          "DTS 5.1",
			AudioLanguages: []string{"English"},
		}),
		"no lang": withGenre(api.UploadSubject{
			Type:       "REMUX",
			Container:  "mkv",
			VideoCodec: "AVC",
			Audio:      "DTS 5.1",
		}),
		"no extension": withGenre(api.UploadSubject{
			Type:           "REMUX",
			VideoCodec:     "AVC",
			Audio:          "DTS 5.1",
			AudioLanguages: []string{"English"},
		}),
	}
	for name, meta := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := attributeIDs(meta); err == nil {
				t.Fatal("attributeIDs accepted an upload without a required ASC attribute")
			}
		})
	}
}

func withGenre(meta api.UploadSubject) api.UploadSubject {
	meta.ProviderMetadata = api.SourceScopedMetadata{TMDB: &api.TMDBMetadata{GenreIDs: "18"}}
	return meta
}

func TestAttributeIDsUseTheOriginalAudioWhenADubIsDefault(t *testing.T) {
	meta := api.UploadSubject{
		Type:              "REMUX",
		Container:         "mkv",
		VideoCodec:        "HEVC",
		Audio:             "DD+ 5.1",
		AudioLanguages:    []string{"Portuguese", "Japanese"},
		SubtitleLanguages: []string{"Portuguese"},
		ProviderMetadata:  api.SourceScopedMetadata{TMDB: &api.TMDBMetadata{GenreIDs: "18"}},
		LanguageFacts: api.LanguageFacts{
			OriginalLanguagesKnown: true,
			OriginalLanguages:      []string{"Japanese"},
			Tracks: []api.MediaTrackFacts{
				audioTrack("Portuguese", "DD+ 5.1", true, api.AudioRoleProgramme),
				audioTrack("Japanese", "DTS-HD MA 5.1", false, api.AudioRoleProgramme),
			},
		},
	}
	got, err := attributeIDs(meta)
	if err != nil {
		t.Fatalf("attributeIDs: %v", err)
	}
	if !slices.Contains(got, 159) || slices.Contains(got, 161) {
		t.Fatalf("attributeIDs = %v, want DTS-HD-MA (159) and not E-AC-3 (161)", got)
	}
}
