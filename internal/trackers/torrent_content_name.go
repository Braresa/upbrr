// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package trackers

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/autobrr/go-torrent/metainfo"

	"github.com/autobrr/upbrr/internal/config"
	"github.com/autobrr/upbrr/pkg/api"
)

var (
	contentNameUnsafe     = strings.NewReplacer(`/`, "", `\`, "", ":", "", "*", "", "?", "", `"`, "", "<", "", ">", "", "|", "")
	contentNameSeparators = regexp.MustCompile(`[\s.]+`)
	contentNameExtension  = regexp.MustCompile(`^\.[A-Za-z0-9]{2,4}$`)
)

// TorrentContentName renders a release name as a file or folder name: words
// separated by dots, as trackers ask of personal releases, without characters
// that file systems reject.
func TorrentContentName(releaseName string) string {
	name := contentNameUnsafe.Replace(strings.TrimSpace(releaseName))
	name = contentNameSeparators.ReplaceAllString(name, ".")
	return strings.Trim(name, ".")
}

// trackerTorrentContentName returns the content name for a tracker that opted
// in, or "" to keep the source name. It needs the reviewed projection, whose
// upload name is the one the adapter submits.
func trackerTorrentContentName(
	trackerConfig config.TrackerConfig,
	projections map[string]api.TrackerReleaseProjection,
	tracker string,
) string {
	if !trackerConfig.RenameTorrentContent {
		return ""
	}
	projection, ok := projections[normalizeTrackerName(tracker)]
	if !ok {
		return ""
	}
	return TorrentContentName(projection.UploadReleaseName)
}

// renameTorrentContent renames the single file (keeping its extension) or the
// root folder. Piece hashes do not cover names, so no rehash is needed. v2
// file trees carry names of their own and are left alone.
func renameTorrentContent(info *metainfo.Info, contentName string) {
	contentName = strings.TrimSpace(contentName)
	if contentName == "" || info.MetaVersion != 0 || info.FileTree.NumEntries() != 0 {
		return
	}
	name := contentName
	if len(info.Files) == 0 {
		if ext := filepath.Ext(info.BestName()); contentNameExtension.MatchString(ext) {
			name += ext
		}
	}
	info.Name = name
	if info.NameUtf8 != "" {
		info.NameUtf8 = name
	}
}
