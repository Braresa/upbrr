// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package asc

import (
	"slices"
	"testing"

	"github.com/autobrr/upbrr/pkg/api"
)

func TestManualOriginalLanguageDecidesBrazilianTitles(t *testing.T) {
	for _, test := range []struct {
		name     string
		provider string
		manual   string
		want     bool
	}{
		{"provider only", "pt", "", true},
		{"manual Portuguese over provider Japanese", "ja", "pt", true},
		{"manual Japanese over provider Portuguese", "pt", "ja", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			meta := ranSubject()
			meta.ProviderMetadata.TMDB.OriginalLanguage = test.provider
			if test.manual != "" {
				meta.EffectiveMetadata.OriginalLanguage = test.manual
				meta.EffectiveMetadata.OriginalLanguageProvenance = api.FactProvenanceManual
			}
			if got := brazilianTitle(meta); got != test.want {
				t.Fatalf("brazilianTitle = %t, want %t", got, test.want)
			}
		})
	}
}

func TestManualGenresReplaceProviderGenres(t *testing.T) {
	meta := ranSubject()
	meta.EffectiveMetadata.Genres = []string{"Drama", "science fiction"}
	meta.EffectiveMetadata.GenresProvenance = api.FactProvenanceManual
	if got, want := genreAttributes(meta), []int{231, 236}; !slices.Equal(got, want) {
		t.Fatalf("genreAttributes = %v, want %v", got, want)
	}
}

func TestManualYearWinsOverReleaseAndProvider(t *testing.T) {
	meta := ranSubject()
	meta.ProviderMetadata.TMDB.Year = 1985
	meta.EffectiveMetadata.Year = 1986
	meta.EffectiveMetadata.YearProvenance = api.FactProvenanceManual
	fields, err := uploadFields(meta, uploadOptions{mediaInfo: "General"})
	if err != nil {
		t.Fatalf("uploadFields: %v", err)
	}
	if got := fields["year"]; !slices.Equal(got, []string{"1986"}) {
		t.Fatalf("year = %v, want [1986]", got)
	}
}
