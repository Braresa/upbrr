// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package asc

import (
	"context"
	"fmt"
	"strings"

	"github.com/autobrr/upbrr/internal/languageutil"
	"github.com/autobrr/upbrr/internal/trackers"
	"github.com/autobrr/upbrr/internal/trackers/impl/standalone"
	"github.com/autobrr/upbrr/pkg/api"
)

func validationPolicy() trackers.ValidationPolicyBinding {
	return trackers.ValidationPolicyBinding{
		ID: "standalone-asc-api-v1",
		Check: func(ctx context.Context, subject api.TrackerValidationSubject, _ api.Logger) ([]api.RuleFailure, error) {
			if err := ctx.Err(); err != nil {
				return nil, fmt.Errorf("context canceled: %w", err)
			}
			return validationFailures(standalone.UploadSubjectForValidation(subject)), nil
		},
	}
}

// validationFailures applies the upload rules (section 15) that upbrr can check
// before sending. The site checks the rest and answers with blocks, staff
// reviews or warnings.
func validationFailures(meta api.UploadSubject) []api.RuleFailure {
	var failures []api.RuleFailure
	if _, err := categoryID(meta); err != nil {
		failures = append(failures, trackers.NewRuleFailure("asc_category",
			"ASC uploads from upbrr support only movies and series", api.RuleDispositionStrict))
	}
	if meta.Identity.IMDBID == 0 {
		failures = append(failures, trackers.NewRuleFailure("required_provider_id",
			"missing IMDb ID", api.RuleDispositionStrict))
	}
	audioPT := hasPortuguese(meta.AudioLanguages)
	if !brazilianTitle(meta) {
		if !audioPT && !hasPortuguese(meta.SubtitleLanguages) {
			failures = append(failures, trackers.NewRuleFailure("asc_portuguese_required",
				"foreign titles need Portuguese audio or subtitles (rule 15.2.11)", api.RuleDispositionStrict))
		} else if !audioPT && strings.EqualFold(strings.TrimSpace(meta.Type), "REMUX") {
			failures = append(failures, trackers.NewRuleFailure("asc_remux_dubbing",
				"REMUX needs official Portuguese dubbing unless the title never had one (rule 15.2.6)", api.RuleDispositionWaivable))
		}
	}
	if container := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(meta.Container), ".")); container != "" &&
		container != "mkv" && !standaloneDisc(meta) {
		failures = append(failures, trackers.NewRuleFailure("asc_trumpable_container",
			"files outside MKV are accepted as Trumpable (rule 15.2.8)", api.RuleDispositionAdvisory))
	}
	return failures
}

func hasPortuguese(languages []string) bool {
	for _, language := range languages {
		if normalizeLanguage(language) == "portuguese" || languageutil.SameLanguage(language, "pt") {
			return true
		}
	}
	return false
}

// brazilianTitle reports national content, which is exempt from the
// Portuguese audio and subtitle rules.
func brazilianTitle(meta api.UploadSubject) bool {
	var provider string
	if meta.ProviderMetadata.TMDB != nil {
		provider = meta.ProviderMetadata.TMDB.OriginalLanguage
	}
	return languageutil.SameLanguage(trackers.PreferredOriginalLanguage(meta, provider), "pt")
}

func standaloneDisc(meta api.UploadSubject) bool {
	switch strings.ToUpper(strings.TrimSpace(meta.DiscType)) {
	case "BDMV", "DVD", "HDDVD":
		return true
	}
	return false
}
