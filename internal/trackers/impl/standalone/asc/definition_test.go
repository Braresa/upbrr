// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package asc

import "testing"

func TestNewBuildsTheAPIDefinition(t *testing.T) {
	definition := New()
	if definition.Name() != "ASC" {
		t.Fatalf("name = %q", definition.Name())
	}
	if definition.ReleaseNamePolicy().ID != "standalone/asc/v5" {
		t.Fatalf("name policy = %q", definition.ReleaseNamePolicy().ID)
	}
}
