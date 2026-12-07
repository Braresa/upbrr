// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package asc

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"github.com/autobrr/upbrr/internal/config"
	"github.com/autobrr/upbrr/internal/languageutil"
	"github.com/autobrr/upbrr/internal/trackers"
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

var (
	// 16.12.1: E-AC-3 is DDP and DTS:X is DTS-X.
	audioReplacer = strings.NewReplacer("DD+", "DDP", "DTS:X", "DTS-X")
	// 16.12.1: the channels follow the codec without a separator (DTS-HD.MA5.1).
	audioChannels = regexp.MustCompile(`\s+(\d\.\d)\b`)
	// 16.2.4: characters removed from the name; & becomes "and".
	forbiddenCharacters = strings.NewReplacer(
		"&", " and ", ",", "", ":", "", ";", "", "!", "", "?", "", "*", "", `"`, "", "'", "", "’", "",
		"(", "", ")", "", "<", "", ">", "", "/", " ", `\`, " ", "|", " ",
	)
	stripAccents = transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
)

func applyNameDefaults(editor *trackers.NameEditor, meta api.UploadSubject, cfg config.TrackerConfig) error {
	if err := applyOriginalAudio(editor, meta); err != nil {
		return err
	}
	if err := normalizeComponents(editor); err != nil {
		return err
	}
	if err := normalizeGroup(editor, meta); err != nil {
		return err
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
	for _, role := range []api.ReleaseNameRole{api.NameRoleDualAudio, api.NameRoleDubbed} {
		if err := editor.Omit(role); err != nil {
			return fmt.Errorf("omit ASC %s marker: %w", role, err)
		}
	}
	// Full discs carry no DUAL/MULTi (16.4).
	if standaloneDisc(meta) {
		return nil
	}
	label := languageMarker(meta.AudioLanguages)
	if label == "" {
		return nil
	}
	if err := insertOriginalGroup(editor, meta, cfg); err != nil {
		return err
	}
	if err := editor.InsertBefore(api.NameRoleDualAudio, label, api.NameRoleGroup); err != nil {
		return fmt.Errorf("insert ASC language marker: %w", err)
	}
	return nil
}

// applyOriginalAudio names the audio after the original-language track, even
// when a dub is the default (16.12.1). Releases without an original track
// (dubbed only) keep the generated audio, which is the Portuguese one.
func applyOriginalAudio(editor *trackers.NameEditor, meta api.UploadSubject) error {
	if standaloneDisc(meta) {
		return nil
	}
	if audio, ok := editor.Component(api.NameRoleAudio); !ok || !audio.Present || audio.Manual {
		return nil
	}
	label := originalAudioLabel(meta)
	if label == "" {
		return nil
	}
	if err := editor.Set(api.NameRoleAudio, label); err != nil {
		return fmt.Errorf("set ASC original audio: %w", err)
	}
	return nil
}

// originalAudioLabel returns the audio label (codec and channels) of the
// original-language programme track: the default one, otherwise the first in
// file order. It is empty when no original track is known.
func originalAudioLabel(meta api.UploadSubject) string {
	if meta.LanguageFacts.AudioAbsent {
		return ""
	}
	label := ""
	for _, track := range meta.LanguageFacts.Tracks {
		if meta.LanguageFacts.ProgrammeAudioOrigin(track) != api.TrackAudioOriginal || strings.TrimSpace(track.AudioLabel) == "" {
			continue
		}
		if track.DefaultKnown && track.Default {
			return strings.TrimSpace(track.AudioLabel)
		}
		if label == "" {
			label = strings.TrimSpace(track.AudioLabel)
		}
	}
	return label
}

// normalizeComponents applies 16.2.4 (characters) and 16.12.1 (audio) to every
// generated component. Technical terms keep their hyphens and dots (16.2.5).
func normalizeComponents(editor *trackers.NameEditor) error {
	for _, role := range editor.PresentRoles() {
		component, _ := editor.Component(role)
		value := component.Value
		if role == api.NameRoleAudio {
			value = audioChannels.ReplaceAllString(audioReplacer.Replace(value), "$1")
		}
		value, _, _ = transform.String(stripAccents, value)
		value = strings.Join(strings.Fields(forbiddenCharacters.Replace(value)), " ")
		if value == "" {
			if err := editor.Omit(role); err != nil {
				return fmt.Errorf("omit empty ASC %s: %w", role, err)
			}
			continue
		}
		if value != component.Value {
			if err := editor.Set(role, value); err != nil {
				return fmt.Errorf("normalize ASC %s: %w", role, err)
			}
		}
	}
	return nil
}

// normalizeGroup names releases without a known group NoGroup.
func normalizeGroup(editor *trackers.NameEditor, meta api.UploadSubject) error {
	tag := strings.TrimSpace(strings.TrimPrefix(meta.Tag, "-"))
	if tag == "" {
		if group, ok := editor.Component(api.NameRoleGroup); ok && group.Present {
			tag = strings.TrimSpace(strings.TrimPrefix(group.Value, "-"))
		}
	}
	if tag != "" && !isNoGroupTag(tag) {
		return nil
	}
	if err := editor.Set(api.NameRoleGroup, "-NoGroup"); err != nil {
		return fmt.Errorf("set ASC no-group suffix: %w", err)
	}
	if err := editor.Include(api.NameRoleGroup); err != nil {
		return fmt.Errorf("include ASC no-group suffix: %w", err)
	}
	return nil
}

func isNoGroupTag(tag string) bool {
	switch strings.ToLower(strings.TrimSpace(tag)) {
	case "nogrp", "nogroup", "unknown", "-unk-":
		return true
	}
	return false
}

// insertOriginalGroup keeps the original group when the release carries the
// uploader's own tag: Name-ORIG.DUAL-TAG (16.12.7).
func insertOriginalGroup(editor *trackers.NameEditor, meta api.UploadSubject, cfg config.TrackerConfig) error {
	customTag := strings.TrimSpace(strings.TrimPrefix(cfg.TagForCustomRelease, "-"))
	originalGroup := originalGroupFor(meta, customTag)
	group, ok := editor.Component(api.NameRoleGroup)
	if customTag == "" || originalGroup == "" || strings.EqualFold(customTag, originalGroup) || !ok || !group.Present ||
		!strings.EqualFold(strings.TrimPrefix(group.Value, "-"), customTag) {
		return nil
	}
	if err := editor.InsertBefore(api.NameRoleOriginalGroup, "-"+originalGroup, api.NameRoleGroup); err != nil {
		return fmt.Errorf("insert ASC original group: %w", err)
	}
	if err := editor.SetJoin(api.NameRoleOriginalGroup, ""); err != nil {
		return fmt.Errorf("attach ASC original group: %w", err)
	}
	return nil
}

// originalGroupFor returns the group the release came from. A file already
// named for ASC ends in -ORIG.DUAL-TAG, so its parsed group is the uploader's
// own tag; the original group is then read from that pattern in the name.
func originalGroupFor(meta api.UploadSubject, customTag string) string {
	original := strings.TrimSpace(meta.OriginalReleaseGroup)
	if customTag == "" || (original != "" && !strings.EqualFold(original, customTag)) {
		return original
	}
	base := filepath.Base(strings.TrimRight(strings.TrimSpace(meta.SourcePath), `/\`))
	if ext := filepath.Ext(base); videoExtensions[strings.ToLower(ext)] {
		base = strings.TrimSuffix(base, ext)
	}
	pattern := regexp.MustCompile(`(?i)-([A-Za-z0-9]+)\.(?:DUAL|MULTi)-` + regexp.QuoteMeta(customTag) + `$`)
	if match := pattern.FindStringSubmatch(base); match != nil {
		return match[1]
	}
	return original
}

// languageMarker returns DUAL for two languages with Portuguese and MULTi for
// three or more (16.12.3–16.12.6). Languages, not tracks, are counted.
func languageMarker(languages []string) string {
	if !hasPortuguese(languages) {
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
