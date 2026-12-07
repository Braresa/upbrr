// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package preparedrelease

import (
	"testing"

	"github.com/autobrr/upbrr/pkg/api"
)

// A Release group correction replaces the effective group used by naming and
// group checks, but the group detected from the source must stay available so
// localized policies can keep it before a custom release group tag.
func TestReleaseGroupCorrectionKeepsOriginalGroup(t *testing.T) {
	t.Parallel()
	_, input, detector, restart := sceneGroupPreparation(t)
	detector.name = "Example.Movie.2026.1080p.WEB-DL.H.264-GrP"
	input.Instructions.ReleaseName.Tag = new("OTHER")

	module := restart()
	prepared, err := module.Prepare(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	assertOriginalGroupProjection(t, module, prepared.Release)

	module = restart()
	reused, err := module.Prepare(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	if reused.Release.Generation != prepared.Release.Generation || detector.calls != 1 {
		t.Fatalf("restart generation=%d detector calls=%d, want %d/1", reused.Release.Generation, detector.calls, prepared.Release.Generation)
	}
	assertOriginalGroupProjection(t, module, reused.Release)
}

func assertOriginalGroupProjection(t *testing.T, module *Module, release api.PreparedRelease) {
	t.Helper()
	if release.Naming.Group != "OTHER" || release.Naming.OriginalGroup != "GrP" {
		t.Fatalf("prepared group/original = %q/%q, want OTHER/GrP", release.Naming.Group, release.Naming.OriginalGroup)
	}
	ref := api.ReleaseRef{SourcePath: release.Source.SourcePath, Generation: release.Generation}
	upload, err := module.ResolveUploadSubject(t.Context(), api.UploadSubjectInput{Release: ref})
	if err != nil {
		t.Fatal(err)
	}
	if upload.Tag != "-OTHER" || upload.Release.Group != "OTHER" || upload.OriginalReleaseGroup != "GrP" {
		t.Fatalf("upload tag=%q group=%q original=%q, want -OTHER/OTHER/GrP", upload.Tag, upload.Release.Group, upload.OriginalReleaseGroup)
	}
}

// Generations persisted before the original group fact existed carry no
// original group, so they must be recollected instead of reused.
func TestPrepareRecollectsOriginalGroupAfterRestart(t *testing.T) {
	path := writePreparedTestFile(t, "Example.Movie.2026.mkv", "synthetic media")
	store := newMemoryStore()
	input := api.PrepareInput{SourcePath: path}
	previous, err := newTestModule(t, store, &recordingCollector{}).Prepare(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	stale := previous.Release
	stale.Compatibility.ContractVersion = "prepared-release-v97-tv-disc-scope-evidence"
	store.mu.Lock()
	store.current[canonicalSourceKey(path)] = stale
	store.mu.Unlock()

	collector := &clientEvidenceTestCollector{}
	restarted := newTestModule(t, store, collector)
	current, err := restarted.Prepare(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	if collector.collectCount() != 1 || current.Release.Generation != previous.Release.Generation+1 ||
		current.Release.Compatibility.ContractVersion != ContractVersion {
		t.Fatalf("pre-original-group facts reused: generation=%d calls=%d contract=%s",
			current.Release.Generation, collector.collectCount(), current.Release.Compatibility.ContractVersion)
	}
}
