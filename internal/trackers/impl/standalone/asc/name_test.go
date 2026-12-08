// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package asc

import (
	"strings"
	"testing"

	"github.com/autobrr/upbrr/internal/config"
	"github.com/autobrr/upbrr/internal/metadata"
	"github.com/autobrr/upbrr/internal/trackers"
	"github.com/autobrr/upbrr/pkg/api"
)

// The expected names follow section 16 of the ASC rules (2026-12-01): dots as
// separators, DDP for E-AC-3, DUAL/MULTi before the group, series without a
// year, and a second tag after the original group (16.12.7).
func TestReleaseNameFollowsSection16(t *testing.T) {
	cases := []struct {
		name      string
		request   api.ReleaseNameRequest
		tv        bool
		languages []string
		original  string
		customTag string
		facts     api.LanguageFacts
		source    string
		want      string
	}{
		{
			name: "UHD remux with dubbing added by another group",
			request: api.ReleaseNameRequest{
				Category:   "MOVIE",
				Type:       "REMUX",
				Title:      "Ran",
				Year:       1985,
				Resolution: "2160p",
				Source:     "BluRay",
				UHD:        "UHD",
				HDR:        "DV HDR",
				VideoCodec: "HEVC",
				Audio:      "DTS-HD MA 5.1",
				Tag:        "-BRAESA",
			},
			languages: []string{"Portuguese", "Japanese"},
			original:  "LUMiERE",
			customTag: "BRAESA",
			want:      "Ran.1985.2160p.UHD.BluRay.REMUX.DV.HDR.HEVC.DTS-HD.MA5.1-LUMiERE.DUAL-BRAESA",
		},
		{
			name: "web-dl dual audio from the releasing group",
			request: api.ReleaseNameRequest{
				Category:   "MOVIE",
				Type:       "WEBDL",
				Title:      "Inside Out 2",
				Year:       2024,
				Resolution: "2160p",
				Source:     "WEB-DL",
				Service:    "DSNP",
				HDR:        "DV HDR",
				VideoCodec: "H.265",
				Audio:      "DD+ 5.1 Atmos",
				Tag:        "-ASC",
			},
			languages: []string{"English", "Portuguese"},
			want:      "Inside.Out.2.2024.2160p.DSNP.WEB-DL.DDP5.1.Atmos.DV.HDR.H.265.DUAL-ASC",
		},
		{
			name: "season pack without year",
			request: api.ReleaseNameRequest{
				Category:   "TV",
				Type:       "WEBDL",
				Title:      "The Bear",
				Year:       2022,
				Season:     "S03",
				Resolution: "1080p",
				Source:     "WEB-DL",
				Service:    "DSNP",
				VideoCodec: "H.264",
				Audio:      "DD+ 5.1",
				Tag:        "-ASC",
			},
			tv:        true,
			languages: []string{"English", "Portuguese"},
			want:      "The.Bear.S03.1080p.DSNP.WEB-DL.DDP5.1.H.264.DUAL-ASC",
		},
		{
			name: "three languages with Portuguese are MULTi",
			request: api.ReleaseNameRequest{
				Category:    "MOVIE",
				Type:        "ENCODE",
				Title:       "Heat",
				Year:        1995,
				Resolution:  "1080p",
				Source:      "BluRay",
				VideoEncode: "x264",
				Audio:       "DTS-HD MA 5.1",
				Tag:         "-ASC",
			},
			languages: []string{"English", "Portuguese", "Spanish"},
			want:      "Heat.1995.1080p.BluRay.DTS-HD.MA5.1.x264.MULTi-ASC",
		},
		{
			name: "original audio only has no language tag",
			request: api.ReleaseNameRequest{
				Category:   "MOVIE",
				Type:       "WEBDL",
				Title:      "Past Lives",
				Year:       2023,
				Resolution: "1080p",
				Source:     "WEB-DL",
				Service:    "AMZN",
				VideoCodec: "H.264",
				Audio:      "DD+ 5.1",
				Tag:        "-ASC",
			},
			languages: []string{"English"},
			want:      "Past.Lives.2023.1080p.AMZN.WEB-DL.DDP5.1.H.264-ASC",
		},
		{
			name: "edition and forbidden characters (16.2.4, 16.14)",
			request: api.ReleaseNameRequest{
				Category:    "MOVIE",
				Type:        "ENCODE",
				Title:       "Spider-Man: Across the Spider-Verse",
				Year:        2023,
				Edition:     "Director's Cut",
				Resolution:  "1080p",
				Source:      "BluRay",
				VideoEncode: "x264",
				Audio:       "TrueHD 7.1 Atmos",
				Tag:         "-ASC",
			},
			languages: []string{"English"},
			want:      "Spider-Man.Across.the.Spider-Verse.2023.Directors.Cut.1080p.BluRay.TrueHD7.1.Atmos.x264-ASC",
		},
		{
			name: "accents and ampersand in a Brazilian title",
			request: api.ReleaseNameRequest{
				Category:   "MOVIE",
				Type:       "WEBDL",
				Title:      "Coração & Alma (Ação!) <Extra>",
				Year:       2024,
				Resolution: "1080p",
				Source:     "WEB-DL",
				Service:    "GLBO",
				VideoCodec: "H.264",
				Audio:      "AAC 2.0",
				Tag:        "-ASC",
			},
			languages: []string{"Portuguese"},
			want:      "Coracao.and.Alma.Acao.Extra.2024.1080p.GLBO.WEB-DL.AAC2.0.H.264-ASC",
		},
		{
			name: "audio comes from the original-language track, not the default dub (16.12.1)",
			request: api.ReleaseNameRequest{
				Category:   "MOVIE",
				Type:       "REMUX",
				Title:      "Ran",
				Year:       1985,
				Resolution: "2160p",
				Source:     "BluRay",
				UHD:        "UHD",
				HDR:        "DV HDR",
				VideoCodec: "HEVC",
				Audio:      "DD+ 5.1",
				Tag:        "-ASC",
			},
			languages: []string{"Portuguese", "Japanese"},
			facts: api.LanguageFacts{
				OriginalLanguagesKnown: true,
				OriginalLanguages:      []string{"Japanese"},
				Tracks: []api.MediaTrackFacts{
					audioTrack("Portuguese", "DD+ 5.1", true, api.AudioRoleProgramme),
					audioTrack("Japanese", "DTS-HD MA 5.1", false, api.AudioRoleProgramme),
					audioTrack("Japanese", "AC-3 2.0", false, api.AudioRoleCommentary),
				},
			},
			want: "Ran.1985.2160p.UHD.BluRay.REMUX.DV.HDR.HEVC.DTS-HD.MA5.1.DUAL-ASC",
		},
		{
			name: "dubbed-only release keeps the Portuguese track (16.12.1)",
			request: api.ReleaseNameRequest{
				Category:   "MOVIE",
				Type:       "WEBDL",
				Title:      "Past Lives",
				Year:       2023,
				Resolution: "1080p",
				Source:     "WEB-DL",
				Service:    "AMZN",
				VideoCodec: "H.264",
				Audio:      "DD+ 5.1",
				Tag:        "-ASC",
			},
			languages: []string{"Portuguese"},
			facts: api.LanguageFacts{
				OriginalLanguagesKnown: true,
				OriginalLanguages:      []string{"Korean"},
				Tracks:                 []api.MediaTrackFacts{audioTrack("Portuguese", "DD+ 5.1", true, api.AudioRoleProgramme)},
			},
			want: "Past.Lives.2023.1080p.AMZN.WEB-DL.DDP5.1.H.264-ASC",
		},
		{
			name: "file already named for ASC keeps the original group from its name (16.12.7)",
			request: api.ReleaseNameRequest{
				Category:   "MOVIE",
				Type:       "REMUX",
				Title:      "Ran",
				Year:       1985,
				Resolution: "2160p",
				Source:     "BluRay",
				UHD:        "UHD",
				HDR:        "DV HDR",
				VideoCodec: "HEVC",
				Audio:      "DTS-HD MA 5.1",
				Tag:        "-BRAESA",
			},
			languages: []string{"Portuguese", "Japanese"},
			original:  "BRAESA",
			customTag: "BRAESA",
			source:    "/data/uploads/asc/Ran.1985.2160p.UHD.BluRay.REMUX.DV.HDR.HEVC.DTS-HD.MA5.1-LUMiERE.DUAL-BRAESA.mkv",
			want:      "Ran.1985.2160p.UHD.BluRay.REMUX.DV.HDR.HEVC.DTS-HD.MA5.1-LUMiERE.DUAL-BRAESA",
		},
		{
			name: "release without a known group uses NoGroup",
			request: api.ReleaseNameRequest{
				Category:   "MOVIE",
				Type:       "WEBDL",
				Title:      "Past Lives",
				Year:       2023,
				Resolution: "1080p",
				Source:     "WEB-DL",
				Service:    "AMZN",
				VideoCodec: "H.264",
				Audio:      "DD+ 5.1",
			},
			languages: []string{"English"},
			want:      "Past.Lives.2023.1080p.AMZN.WEB-DL.DDP5.1.H.264-NoGroup",
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			generated := metadata.BuildReleaseName(test.request, api.NopLogger{})
			if generated.GeneratedName == nil {
				t.Fatal("BuildReleaseName did not produce a structured document")
			}
			category := api.CanonicalCategoryMovie
			if test.tv {
				category = api.CanonicalCategoryTV
			}
			subject := api.UploadSubject{
				ReleaseName:      generated.Name,
				ReleaseNameNoTag: generated.NameNoTag,
				GeneratedName:    generated.GeneratedName,
				Identity:         api.ExternalIdentity{Category: category},
				Release: api.ReleaseInfo{
					Category: test.request.Category,
					Title:    test.request.Title,
					Year:     test.request.Year,
					Group:    test.request.Tag,
				},
				Tag:                  test.request.Tag,
				AudioLanguages:       test.languages,
				OriginalReleaseGroup: test.original,
				LanguageFacts:        test.facts,
				SourcePath:           test.source,
			}
			prepared, failure := trackers.PrepareInputWithReleaseNamePolicy(trackers.PreparationInput{
				Tracker:       "ASC",
				Meta:          subject,
				TrackerConfig: config.TrackerConfig{TagForCustomRelease: test.customTag},
			}, namePolicy())
			if failure != nil {
				t.Fatal(failure)
			}
			got, err := prepared.ReviewedUploadName()
			if err != nil {
				t.Fatal(err)
			}
			if got != test.want {
				t.Fatalf("name = %q\n want %q", got, test.want)
			}
		})
	}
}

func audioTrack(language, label string, isDefault bool, role api.AudioTrackRole) api.MediaTrackFacts {
	return api.MediaTrackFacts{
		Kind:         api.MediaTrackAudio,
		Codec:        strings.Fields(label)[0],
		AudioLabel:   label,
		Languages:    []string{language},
		Default:      isDefault,
		DefaultKnown: true,
		Role:         role,
	}
}
