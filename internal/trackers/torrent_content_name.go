// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package trackers

import (
	"fmt"
	"os"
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

// personalizeMediaInfo gives a renamed single-file torrent its own MediaInfo
// copy whose Complete name is the file name inside that torrent; the shared
// report keeps the source name for the other trackers.
func personalizeMediaInfo(meta *api.UploadSubject, torrentPath string) error {
	source := strings.TrimSpace(meta.MediaInfoTextPath)
	if source == "" {
		return nil
	}
	torrent, err := metainfo.LoadFromFile(torrentPath)
	if err != nil {
		return fmt.Errorf("load torrent: %w", err)
	}
	info, err := torrent.UnmarshalInfo()
	if err != nil {
		return fmt.Errorf("decode torrent info: %w", err)
	}
	name := info.BestName()
	oldName := filepath.Base(strings.TrimSpace(meta.SourcePath))
	if len(info.Files) != 0 || name == "" || name == oldName {
		return nil
	}
	data, err := os.ReadFile(source)
	if err != nil {
		return fmt.Errorf("read: %w", err)
	}
	lines := strings.Split(string(data), "\n")
	for i, line := range lines {
		if field, _, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(field) == "Complete name" {
			lines[i] = field + ": " + name
		}
	}
	text := strings.Join(lines, "\n")
	if oldName != "" && oldName != "." {
		text = strings.ReplaceAll(text, oldName, name)
	}
	target := torrentPath + ".mediainfo.txt"
	// #nosec G703 -- target sits beside the tracker artifact path that upbrr derives under its own state directory.
	if err := os.WriteFile(target, []byte(text), 0o600); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	meta.MediaInfoTextPath = target
	return nil
}

// TorrentContentNameOf returns the file or root folder name inside a torrent,
// or "" when it cannot be read. Dry runs show it as the name the site sees.
func TorrentContentNameOf(torrentPath string) string {
	if strings.TrimSpace(torrentPath) == "" {
		return ""
	}
	torrent, err := metainfo.LoadFromFile(torrentPath)
	if err != nil {
		return ""
	}
	info, err := torrent.UnmarshalInfo()
	if err != nil {
		return ""
	}
	return info.BestName()
}
