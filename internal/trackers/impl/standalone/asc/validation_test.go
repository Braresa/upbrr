// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package asc

import (
	"testing"

	"github.com/autobrr/upbrr/pkg/api"
)

func TestValidationFailuresFollowUploadRules(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*api.UploadSubject)
		want   map[string]api.RuleDisposition
	}{
		{
			name:   "dual-audio remux passes",
			mutate: func(*api.UploadSubject) {},
			want:   map[string]api.RuleDisposition{},
		},
		{
			name:   "other categories are refused",
			mutate: func(m *api.UploadSubject) { m.Identity.Category = api.CanonicalCategoryUnknown },
			want:   map[string]api.RuleDisposition{"asc_category": api.RuleDispositionStrict},
		},
		{
			name:   "imdb id is required",
			mutate: func(m *api.UploadSubject) { m.Identity.IMDBID = 0 },
			want:   map[string]api.RuleDisposition{"required_provider_id": api.RuleDispositionStrict},
		},
		{
			name: "foreign title needs Portuguese audio or subtitles (15.2.11)",
			mutate: func(m *api.UploadSubject) {
				m.AudioLanguages, m.SubtitleLanguages, m.Type = []string{"Japanese"}, []string{"English"}, "ENCODE"
			},
			want: map[string]api.RuleDisposition{"asc_portuguese_required": api.RuleDispositionStrict},
		},
		{
			name: "remux without Portuguese dubbing needs confirmation (15.2.6)",
			mutate: func(m *api.UploadSubject) {
				m.AudioLanguages, m.SubtitleLanguages = []string{"Japanese"}, []string{"Portuguese"}
			},
			want: map[string]api.RuleDisposition{"asc_remux_dubbing": api.RuleDispositionWaivable},
		},
		{
			name: "Brazilian title is exempt",
			mutate: func(m *api.UploadSubject) {
				m.AudioLanguages, m.SubtitleLanguages = []string{"Portuguese"}, nil
				m.ProviderMetadata.TMDB.OriginalLanguage = "pt"
			},
			want: map[string]api.RuleDisposition{},
		},
		{
			name:   "container other than MKV is Trumpable (15.2.8)",
			mutate: func(m *api.UploadSubject) { m.Container = "mp4" },
			want:   map[string]api.RuleDisposition{"asc_trumpable_container": api.RuleDispositionAdvisory},
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			meta := ranSubject()
			meta.ProviderMetadata.TMDB.OriginalLanguage = "ja"
			test.mutate(&meta)
			got := map[string]api.RuleDisposition{}
			for _, failure := range validationFailures(meta) {
				got[failure.Rule] = failure.Disposition
			}
			if len(got) != len(test.want) {
				t.Fatalf("failures = %v, want %v", got, test.want)
			}
			for rule, disposition := range test.want {
				if got[rule] != disposition {
					t.Fatalf("failures = %v, want %v", got, test.want)
				}
			}
		})
	}
}
