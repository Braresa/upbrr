// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package trackers

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/autobrr/go-torrent/bencode"
	"github.com/autobrr/go-torrent/metainfo"

	"github.com/autobrr/upbrr/internal/config"
	"github.com/autobrr/upbrr/pkg/api"
)

func TestTorrentContentNameUsesDotsLikeAPersonalRelease(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"Ran 1985 2160p UHD BluRay REMUX DV HDR HEVC DDP5.1-LUMiERE DUAL-BRAESA": "Ran.1985.2160p.UHD.BluRay.REMUX.DV.HDR.HEVC.DDP5.1-LUMiERE.DUAL-BRAESA",
		"Ran.1985.2160p.UHD.BluRay.REMUX.DTS-HD.MA5.1-LUMiERE.DUAL-BRAESA":       "Ran.1985.2160p.UHD.BluRay.REMUX.DTS-HD.MA5.1-LUMiERE.DUAL-BRAESA",
		"Title: Part / Two 2020 1080p WEB-DL DD+ 5.1 H.264-GRP":                  "Title.Part.Two.2020.1080p.WEB-DL.DD+.5.1.H.264-GRP",
		"  ": "",
	}
	for input, want := range cases {
		if got := TorrentContentName(input); got != want {
			t.Errorf("TorrentContentName(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestTrackerTorrentContentNameIsOptIn(t *testing.T) {
	t.Parallel()
	projections := map[string]api.TrackerReleaseProjection{
		"CBR": {UploadReleaseName: "Ran 1985 2160p UHD BluRay REMUX DDP5.1-LUMiERE DUAL-BRAESA"},
	}
	if got := trackerTorrentContentName(config.TrackerConfig{}, projections, "CBR"); got != "" {
		t.Fatalf("disabled option renamed to %q", got)
	}
	enabled := config.TrackerConfig{RenameTorrentContent: true}
	if got := trackerTorrentContentName(enabled, projections, "cbr"); got != "Ran.1985.2160p.UHD.BluRay.REMUX.DDP5.1-LUMiERE.DUAL-BRAESA" {
		t.Fatalf("enabled option = %q", got)
	}
	if got := trackerTorrentContentName(enabled, projections, "SAM"); got != "" {
		t.Fatalf("tracker without projection renamed to %q", got)
	}
}

func TestPrepareTrackerUploadTorrentRenamesContent(t *testing.T) {
	t.Parallel()
	private := true
	single := metainfo.Info{
		PieceLength: 16 * 1024,
		Pieces:      bytes.Repeat([]byte{7}, 20),
		Name:        "Release.mkv",
		Length:      4,
		Private:     &private,
	}
	multi := metainfo.Info{
		PieceLength: 16 * 1024,
		Pieces:      bytes.Repeat([]byte{9}, 20),
		Name:        "Release.Folder",
		Private:     &private,
		Files:       []metainfo.FileInfo{{Length: 2, Path: []string{"a.mkv"}}, {Length: 2, Path: []string{"b.mkv"}}},
	}
	hybrid := single
	hybrid.MetaVersion = 2
	cases := []struct {
		name string
		info metainfo.Info
		want string
	}{
		{"single file keeps its extension", single, "New.Name.mkv"},
		{"folder is renamed, files are kept", multi, "New.Name"},
		{"v2 file tree is left alone", hybrid, "Release.mkv"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			tmp := t.TempDir()
			sourcePath := filepath.Join(tmp, "Release.mkv")
			if err := os.WriteFile(sourcePath, []byte("data"), 0o600); err != nil {
				t.Fatal(err)
			}
			infoBytes, err := bencode.Marshal(test.info)
			if err != nil {
				t.Fatal(err)
			}
			basePath := filepath.Join(tmp, "base.torrent")
			writeTestMetaInfo(t, basePath, metainfo.MetaInfo{InfoBytes: infoBytes})
			meta, err := prepareTrackerUploadTorrentWithRegistry(api.UploadSubject{SourcePath: sourcePath, TorrentPath: basePath},
				filepath.Join(tmp, "state", "upbrr.db"), "HDB", config.TrackerConfig{AnnounceURL: "https://new.example/announce"},
				hdbArtifactRegistry(t), "New.Name")
			if err != nil {
				t.Fatalf("prepare: %v", err)
			}
			written := readTestMetaInfo(t, meta.TorrentPath)
			info, err := written.UnmarshalInfo()
			if err != nil {
				t.Fatal(err)
			}
			if info.Name != test.want {
				t.Fatalf("name = %q, want %q", info.Name, test.want)
			}
			if !bytes.Equal(info.Pieces, test.info.Pieces) || len(info.Files) != len(test.info.Files) {
				t.Fatal("pieces or files changed")
			}
		})
	}
}

func TestPrepareTrackerUploadTorrentRenamesTheMediaInfoCompleteName(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	sourcePath := filepath.Join(tmp, "Release.mkv")
	if err := os.WriteFile(sourcePath, []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	mediaInfoPath := filepath.Join(tmp, "MEDIAINFO.txt")
	original := "General\nComplete name                            : Release.mkv\nFormat                                   : Matroska\n"
	if err := os.WriteFile(mediaInfoPath, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	basePath := filepath.Join(tmp, "base.torrent")
	writeTestMetaInfo(t, basePath, metainfo.MetaInfo{InfoBytes: testInfoBytes(t, "")})
	subject := api.UploadSubject{
		SourcePath:        sourcePath,
		TorrentPath:       basePath,
		MediaInfoTextPath: mediaInfoPath,
	}
	dbPath := filepath.Join(tmp, "state", "upbrr.db")
	cfg := config.TrackerConfig{AnnounceURL: "https://new.example/announce"}

	kept, err := prepareTrackerUploadTorrentWithRegistry(subject, dbPath, "HDB", cfg, hdbArtifactRegistry(t), "")
	if err != nil {
		t.Fatal(err)
	}
	if kept.MediaInfoTextPath != mediaInfoPath {
		t.Fatalf("unrenamed torrent moved the MediaInfo to %q", kept.MediaInfoTextPath)
	}

	renamed, err := prepareTrackerUploadTorrentWithRegistry(subject, dbPath, "HDB", cfg, hdbArtifactRegistry(t), "New.Name")
	if err != nil {
		t.Fatal(err)
	}
	if renamed.MediaInfoTextPath == mediaInfoPath {
		t.Fatal("renamed torrent kept the shared MediaInfo")
	}
	text, err := os.ReadFile(renamed.MediaInfoTextPath)
	if err != nil {
		t.Fatal(err)
	}
	if want := "Complete name                            : New.Name.mkv\n"; !bytes.Contains(text, []byte(want)) {
		t.Fatalf("MediaInfo = %q", text)
	}
	if shared, _ := os.ReadFile(mediaInfoPath); string(shared) != original {
		t.Fatalf("shared MediaInfo changed: %q", shared)
	}
}

func TestTorrentContentNameOfReadsTheNameInsideTheTorrent(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "tracker.torrent")
	writeTestMetaInfo(t, path, metainfo.MetaInfo{InfoBytes: testInfoBytes(t, "")})
	if got := TorrentContentNameOf(path); got != "Release.mkv" {
		t.Fatalf("name = %q", got)
	}
	if got := TorrentContentNameOf(filepath.Join(t.TempDir(), "missing.torrent")); got != "" {
		t.Fatalf("missing torrent name = %q", got)
	}
}
