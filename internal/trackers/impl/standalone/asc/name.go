// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package asc

import (
	"fmt"
	"strings"

	"github.com/autobrr/upbrr/internal/config"
	"github.com/autobrr/upbrr/internal/languageutil"
	"github.com/autobrr/upbrr/internal/trackers"
	"github.com/autobrr/upbrr/internal/trackers/impl/unit3d"
	"github.com/autobrr/upbrr/pkg/api"
)

// namePolicy builds the release name of section 16 of the ASC rules. The site
// reads the release name from the .torrent file names, so this name is what
// the upload is checked against, not a field sent to the API.
func namePolicy() trackers.ReleaseNamePolicyBinding {
	return trackers.StructuredReleaseNamePolicy("standalone/asc/v5", trackers.StructuredNamePolicy{
		Defaults:  applyNameDefaults,
		Separator: ".",
	})
}

// audioReplacer writes codec and channels together (16.12.1) and DTS:X as DTS-X.
var audioReplacer = strings.NewReplacer("DTS:X", "DTS-X")

func applyNameDefaults(editor *trackers.NameEditor, meta api.UploadSubject, cfg config.TrackerConfig) error {
	// Group fallback (NoGroup) and DD+ → DDP come from the localized UNIT3D policy.
	if err := unit3d.ApplyLocalizedNameFormatting(editor, meta); err != nil {
		return fmt.Errorf("format ASC name: %w", err)
	}
	if audio, ok := editor.Component(api.NameRoleAudio); ok && audio.Present {
		if err := editor.Set(api.NameRoleAudio, audioReplacer.Replace(audio.Value)); err != nil {
			return fmt.Errorf("format ASC audio: %w", err)
		}
	}
	// 16.2.1: no AKA or double title.
	if err := editor.Omit(api.NameRoleAlternateTitle); err != nil {
		return fmt.Errorf("omit ASC alternate title: %w", err)
	}
	// 16.2.3: series are named without a year.
	if meta.Identity.Category == api.CanonicalCategoryTV {
		if err := editor.Omit(api.NameRoleYear); err != nil {
			return fmt.Errorf("omit ASC series year: %w", err)
		}
	}
	if err := editor.Omit(api.NameRoleDualAudio); err != nil {
		return fmt.Errorf("omit ASC dual-audio marker: %w", err)
	}
	if unit3d.IsDiscType(meta.DiscType) {
		return nil
	}
	label := languageMarker(meta.AudioLanguages)
	if label == "" {
		return nil
	}
	// Inserts DUAL/MULTi before the group and, for a custom release group tag,
	// keeps the original group before it: ...-ORIG.DUAL-TAG (16.12.7).
	if err := unit3d.ApplyLocalizedAudioMarker(editor, meta, cfg, label); err != nil {
		return fmt.Errorf("apply ASC language marker: %w", err)
	}
	return nil
}

// languageMarker returns DUAL for two languages with Portuguese and MULTi for
// three or more (16.12.3–16.12.6). Languages, not tracks, are counted.
func languageMarker(languages []string) string {
	hasPortuguese := false
	for _, language := range languages {
		if normalizeLanguage(language) == "portuguese" || languageutil.SameLanguage(language, "pt") {
			hasPortuguese = true
		}
	}
	if !hasPortuguese {
		return ""
	}
	switch count := languageutil.LanguageIdentityCount(languages); {
	case count >= 3:
		return "MULTi"
	case count == 2:
		return "DUAL"
	}
	return ""
}
