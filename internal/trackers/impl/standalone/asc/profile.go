// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package asc

import (
	"github.com/autobrr/upbrr/internal/trackers"
	authcontract "github.com/autobrr/upbrr/internal/trackers/auth/contract"
	"github.com/autobrr/upbrr/internal/trackers/impl/standalone"
	"github.com/autobrr/upbrr/pkg/api"
)

// bannedGroups is the list from the ASC rules page (bannedGroups), 2026-12-07.
var bannedGroups = []string{
	// Site público: Lança o próprio release com o nome do site (15.1.11).
	"BaixarBluray",
	"BLUDV",
	"Comando.la", //nolint:misspell // banned group name
	"Comando.to", //nolint:misspell // banned group name
	"ComandoTorrents",
	"EZTV",
	"Lapumia",
	"RARBG",
	"StarckFilmes",
	"ThePirateFilmes",
	"TorrentDosFilmes",
	"YIFY",
	"YTS",
	// Retag: Põe a própria tag no release de outro grupo.
	"Alcaide_Kira",
	"AROMA",
	"BOLS",
	"FGT",
	"G4R4Nh40",
	"GuyZo",
	"LAMA",
	"MRCS",
	"PANDEMONiUM",
	"Telly",
	"TWA",
	"TWASERiES",
	// Dados enganosos: Fonte, HDR ou remux que não são o que o nome diz.
	"BiTOR",
	"CaNNIBal",
	"DepraveD",
	"Hiro360",
	"NaNi",
	"PYC",
	"SPDVD",
	"TEKNO3D",
	// Marca no arquivo: Marca d'água na imagem ou propaganda no arquivo.
	"HiQVE",
	"Memoriadatv",
	// Qualidade baixa: Encode fraco, micro encode, remux automático ou áudio ruim.
	"4K4U",
	"afm72",
	"Bandi",
	"Bluespots",
	"CM8",
	"d3g",
	"EMBER",
	"Emmid",
	"FreetheFish",
	"GalaxyTV",
	"Garshasp",
	"Ghost",
	"Grym",
	"HDS",
	"HDT",
	"Hi10",
	"ImE",
	"ION10",
	"iVy",
	"Judas",
	"Langbard",
	"LION",
	"MeGusta",
	"MONOLITH",
	"Natty",
	"NhaNc3",
	"nikt0",
	"OEPlus",
	"OFT",
	"OsC",
	"Panda",
	"PHOCiS",
	"PiRaTeS",
	"PSA",
	"QxR",
	"r00t",
	"Ralphy",
	"RetroPeeps",
	"RZeroX",
	"SAMPA",
	"Sicario",
	"SiCFoI",
	"Silence",
	"SkipTT",
	"SM737",
	"STUTTERSHIT",
	"SWTYBLZ",
	"t3nzin",
	"TAoE",
	"TGx",
	"Tigole",
	"TSP",
	"TSPxL",
	"UnKn0wn",
	"VXT",
	"Vyndros",
	"Will1869",
	"x0r",
}

// Profile returns the ASC tracker backed by the site's API v1: search and
// upload with the account's API key, no browser session.
func Profile() standalone.Profile {
	return standalone.Profile{
		ConnectionProbe:         trackers.ConnectionProbe{Test: testConnection, DraftConfig: trackers.APIKeyProbeConfig},
		Name:                    sourceFlag,
		BaseURL:                 baseURL,
		DescriptionGroup:        "asc",
		UploadContentMode:       trackers.UploadContentModeScreenshots,
		LocalizedMetadataLocale: "pt-BR",
		AuthCapability:          authcontract.APIKeyCapability(sourceFlag),
		PrepareUpload:           prepareUpload,
		ValidationPolicy:        validationPolicy(),
		ReleaseNamePolicy:       namePolicy(),
		NewDuplicateAdapter:     newDuplicateAdapter,
		BannedGroups:            bannedGroups,
		MetadataPolicy: &trackers.TrackerMetadataPolicy{Requirements: []trackers.MetadataRequirement{{
			Scope:       trackers.MetadataScopeAny,
			AnyOf:       []trackers.MetadataField{trackers.MetadataFieldGenres},
			Disposition: api.RuleDispositionStrict,
		}}},
		UploadArtifactPolicy:  &trackers.UploadArtifactPolicy{Source: torrentSource, RequireAnnounce: true},
		AudioPolicy:           &trackers.AudioPolicy{AllowBloat: true},
		TorrentIdentityPolicy: &trackers.TorrentIdentityPolicy{TrackerURLPatterns: []string{"amigos-share.club"}},
	}
}

// New returns a fresh ASC definition from its tracker-local profile.
func New() *standalone.Definition { return standalone.MustNew(Profile()) }
