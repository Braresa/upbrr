// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package pts

import (
	"strings"
	"testing"

	"github.com/autobrr/upbrr/internal/config"
	"github.com/autobrr/upbrr/internal/trackers"
	"github.com/autobrr/upbrr/pkg/api"
)

func TestDescriptionSignatureCanBeDisabled(t *testing.T) {
	assets := trackers.DescriptionAssets{Description: "Body"}
	if got := buildDescription(api.UploadSubject{}, config.DescriptionSettingsConfig{}, assets); !strings.Contains(got, "autobrr/upbrr") {
		t.Fatalf("default description lost the signature: %q", got)
	}
	got := buildDescription(api.UploadSubject{}, config.DescriptionSettingsConfig{DisableSignature: true}, assets)
	if !strings.Contains(got, "Body") || strings.Contains(got, "upbrr") {
		t.Fatalf("description = %q", got)
	}
}
