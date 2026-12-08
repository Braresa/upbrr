// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package bhd

import (
	"strings"
	"testing"

	"github.com/autobrr/upbrr/internal/config"
	"github.com/autobrr/upbrr/internal/trackers"
	"github.com/autobrr/upbrr/pkg/api"
)

func TestDescriptionSignatureCanBeDisabled(t *testing.T) {
	cfg := config.Config{Description: config.DescriptionSettingsConfig{DisableSignature: true}}
	got := buildDescription(api.UploadSubject{}, cfg, trackers.DescriptionAssets{Description: "Body"})
	if strings.Contains(got, "upbrr") {
		t.Fatalf("description = %q", got)
	}
}
