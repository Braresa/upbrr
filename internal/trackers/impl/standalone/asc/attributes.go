// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package asc

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/autobrr/upbrr/internal/metadata/metautil"
	"github.com/autobrr/upbrr/pkg/api"
)

// The attribute ids below come from the Filmes (4) and Séries (3) profiles of
// the ASC upload page, captured on 2026-12-07. Both profiles share the same ids.
// The API rejects an unknown id with "Uma das características escolhidas não
// existe", which surfaces as an upload error if the site renumbers them.

// tmdbGenreAttributes maps TMDB movie and TV genre ids to ASC genre attributes.
var tmdbGenreAttributes = map[int][]int{
	28:    {205},      // Action → Ação
	12:    {206},      // Adventure → Aventura
	16:    {225},      // Animation → Animação
	35:    {227},      // Comedy → Comédia
	80:    {228},      // Crime
	99:    {230},      // Documentary → Documentário
	18:    {231},      // Drama
	10751: {233},      // Family → Família
	14:    {234},      // Fantasy → Fantasia
	36:    {239},      // History → História
	27:    {250},      // Horror → Terror
	10402: {242},      // Music → Música
	9648:  {241},      // Mystery → Mistério
	10749: {246},      // Romance
	878:   {236},      // Science Fiction → Ficção Científica
	10770: {237},      // TV Movie → Filme de TV
	53:    {251},      // Thriller
	10752: {210},      // War → Guerra
	37:    {235},      // Western → Faroeste
	10759: {205, 206}, // Action & Adventure → Ação, Aventura
	10762: {240},      // Kids → Infantil
	10763: {244},      // News → Programa de TV
	10764: {245},      // Reality → Reality Show
	10765: {236, 234}, // Sci-Fi & Fantasy → Ficção Científica, Fantasia
	10766: {243},      // Soap → Novela
	10767: {249},      // Talk → Talk Show
	10768: {210},      // War & Politics → Guerra
}

// tmdbGenreNames maps TMDB genre names, as manual genre corrections hold
// them, to TMDB genre ids.
var tmdbGenreNames = map[string]int{
	"action":             28,
	"adventure":          12,
	"animation":          16,
	"comedy":             35,
	"crime":              80,
	"documentary":        99,
	"drama":              18,
	"family":             10751,
	"fantasy":            14,
	"history":            36,
	"horror":             27,
	"music":              10402,
	"mystery":            9648,
	"romance":            10749,
	"science fiction":    878,
	"tv movie":           10770,
	"thriller":           53,
	"war":                10752,
	"western":            37,
	"action & adventure": 10759,
	"kids":               10762,
	"news":               10763,
	"reality":            10764,
	"sci-fi & fantasy":   10765,
	"soap":               10766,
	"talk":               10767,
	"war & politics":     10768,
}

const animeGenreAttribute = 272

// languageAttributes maps upbrr language names to the ASC "Idioma" (audio) and
// "Legenda" (subtitle) attribute ids. upbrr does not separate Brazilian from
// European Portuguese, so Portuguese maps to Português (Brasil).
var languageAttributes = map[string]struct{ audio, subtitle int }{
	"german":     {26, 517},
	"bulgarian":  {503, 518},
	"chinese":    {32, 519},
	"mandarin":   {32, 519},
	"cantonese":  {32, 519},
	"korean":     {34, 520},
	"danish":     {504, 521},
	"spanish":    {24, 522},
	"finnish":    {505, 523},
	"french":     {506, 524},
	"hindi":      {507, 525},
	"dutch":      {508, 526},
	"indonesian": {509, 527},
	"english":    {27, 528},
	"italian":    {510, 529},
	"japanese":   {31, 530},
	"norwegian":  {511, 531},
	"polish":     {512, 533},
	"portuguese": {28, 534},
	"russian":    {25, 536},
	"swedish":    {514, 537},
	"thai":       {515, 538},
	"turkish":    {516, 539},
}

const (
	otherAudioLanguageAttribute    = 29
	otherSubtitleLanguageAttribute = 532
	noSubtitleAttribute            = 540
)

var qualityAttributes = map[string]int{
	"REMUX":  253,
	"WEBDL":  59,
	"WEBRIP": 254,
	"ENCODE": 255,
	"BDRIP":  255,
	"DISC":   256,
	"HDTV":   53,
	"DVDRIP": 44,
}

var containerAttributes = map[string]int{
	"avi":  89,
	"iso":  105,
	"m2ts": 91,
	"mkv":  92,
	"mp4":  94,
	"ts":   100,
	"vob":  101,
}

const (
	dolbyVisionAttribute = 260
	hdr10Attribute       = 261
	hdr10PlusAttribute   = 262
	hlgAttribute         = 263
	dolbyAtmosAttribute  = 264
	dtsXAttribute        = 265
)

// attributeIDs builds the ASC attribute_ids[] list in the order of the upload
// form: genres, audio languages, subtitles, quality, extension, video codec,
// dynamic range, audio codec and immersive audio.
func attributeIDs(meta api.UploadSubject) ([]int, error) {
	var ids []int
	var missing []string

	genres := genreAttributes(meta)
	if len(genres) == 0 {
		missing = append(missing, "Gêneros")
	}
	ids = append(ids, genres...)

	audio := audioLanguageAttributes(meta.AudioLanguages)
	if len(audio) == 0 {
		missing = append(missing, "Idioma")
	}
	ids = append(ids, audio...)
	ids = append(ids, subtitleLanguageAttributes(meta.SubtitleLanguages)...)

	if quality, ok := qualityAttributes[strings.ToUpper(strings.TrimSpace(meta.Type))]; ok {
		ids = append(ids, quality)
	} else {
		missing = append(missing, "Qualidade")
	}
	if container, ok := containerAttribute(meta); ok {
		ids = append(ids, container)
	} else {
		missing = append(missing, "Extensão")
	}
	if codec, ok := videoCodecAttribute(meta); ok {
		ids = append(ids, codec)
	} else {
		missing = append(missing, "Codec de vídeo")
	}
	ids = append(ids, hdrAttributes(meta.HDR)...)
	audioLabel := meta.Audio
	if original := originalAudioLabel(meta); original != "" && !standaloneDisc(meta) {
		audioLabel = original
	}
	codec, immersive, ok := audioAttributes(audioLabel)
	if !ok {
		missing = append(missing, "Codec de áudio")
	} else {
		ids = append(ids, codec)
		if immersive != 0 {
			ids = append(ids, immersive)
		}
	}

	if len(missing) > 0 {
		return nil, fmt.Errorf("trackers: ASC cannot determine required attributes: %s", strings.Join(missing, ", "))
	}
	return ids, nil
}

func genreAttributes(meta api.UploadSubject) []int {
	var ids []int
	if meta.EffectiveMetadata.GenresProvenance.IsManual() {
		for _, name := range meta.EffectiveMetadata.Genres {
			ids = appendUnique(ids, tmdbGenreAttributes[tmdbGenreNames[strings.ToLower(strings.TrimSpace(name))]]...)
		}
	} else if tmdb := meta.ProviderMetadata.TMDB; tmdb != nil {
		for _, raw := range strings.Split(tmdb.GenreIDs, ",") {
			id, err := strconv.Atoi(strings.TrimSpace(raw))
			if err != nil {
				continue
			}
			ids = appendUnique(ids, tmdbGenreAttributes[id]...)
		}
	}
	if meta.Anime {
		ids = appendUnique(ids, animeGenreAttribute)
	}
	return ids
}

func audioLanguageAttributes(languages []string) []int {
	var ids []int
	for _, language := range languages {
		key := normalizeLanguage(language)
		if key == "" {
			continue
		}
		if mapped, ok := languageAttributes[key]; ok {
			ids = appendUnique(ids, mapped.audio)
		} else {
			ids = appendUnique(ids, otherAudioLanguageAttribute)
		}
	}
	return ids
}

func subtitleLanguageAttributes(languages []string) []int {
	var ids []int
	for _, language := range languages {
		key := normalizeLanguage(language)
		if key == "" {
			continue
		}
		if mapped, ok := languageAttributes[key]; ok {
			ids = appendUnique(ids, mapped.subtitle)
		} else {
			ids = appendUnique(ids, otherSubtitleLanguageAttribute)
		}
	}
	if len(ids) == 0 {
		return []int{noSubtitleAttribute}
	}
	return ids
}

func normalizeLanguage(language string) string {
	key := strings.ToLower(strings.TrimSpace(language))
	switch key {
	case "pt", "pt-br", "por", "português", "portuguese (brazil)", "brazilian portuguese":
		return "portuguese"
	}
	return key
}

func containerAttribute(meta api.UploadSubject) (int, bool) {
	switch strings.ToUpper(strings.TrimSpace(meta.DiscType)) {
	case "BDMV":
		return containerAttributes["m2ts"], true
	case "DVD":
		return containerAttributes["vob"], true
	}
	id, ok := containerAttributes[strings.TrimPrefix(strings.ToLower(strings.TrimSpace(meta.Container)), ".")]
	return id, ok
}

func videoCodecAttribute(meta api.UploadSubject) (int, bool) {
	value := strings.ToUpper(strings.TrimSpace(metautil.FirstNonEmptyTrimmed(meta.VideoEncode, meta.VideoCodec)))
	switch {
	case value == "":
		return 0, false
	case strings.Contains(value, "264"), strings.Contains(value, "AVC"):
		return 184, true
	case strings.Contains(value, "265"), strings.Contains(value, "HEVC"):
		return 185, true
	case strings.Contains(value, "AV1"):
		return 194, true
	case strings.Contains(value, "VC-1"), strings.Contains(value, "VC1"):
		return 187, true
	case strings.Contains(value, "MPEG-2"), strings.Contains(value, "MPEG2"):
		return 178, true
	case strings.Contains(value, "VP9"):
		return 189, true
	case strings.Contains(value, "XVID"), strings.Contains(value, "DIVX"), strings.Contains(value, "MPEG-4"):
		return 196, true
	}
	return 0, false
}

func hdrAttributes(hdr string) []int {
	tokens := strings.Fields(strings.ToUpper(strings.NewReplacer(".", " ", "_", " ").Replace(hdr)))
	var dv, hdr10, hdr10Plus, hlg bool
	for _, token := range tokens {
		switch token {
		case "DV", "DOVI":
			dv = true
		case "HDR10+", "HDR10P":
			hdr10Plus = true
		case "HDR", "HDR10":
			hdr10 = true
		case "HLG":
			hlg = true
		}
	}
	var ids []int
	if dv {
		ids = append(ids, dolbyVisionAttribute)
	}
	if hdr10 {
		ids = append(ids, hdr10Attribute)
	}
	if hdr10Plus {
		ids = append(ids, hdr10PlusAttribute)
	}
	if hlg {
		ids = append(ids, hlgAttribute)
	}
	return ids
}

// audioAttributes returns the ASC audio codec and optional immersive-audio ids
// for upbrr's audio label (for example "DTS-HD MA 5.1" or "DD+ 5.1 Atmos").
func audioAttributes(audio string) (codec, immersive int, ok bool) {
	value := strings.ToUpper(strings.TrimSpace(audio))
	if strings.Contains(value, "ATMOS") {
		immersive = dolbyAtmosAttribute
	}
	switch {
	case value == "":
		return 0, 0, false
	case strings.Contains(value, "DTS:X"), strings.Contains(value, "DTS-X"):
		return 159, dtsXAttribute, true
	case strings.Contains(value, "DTS-HD MA"), strings.Contains(value, "DTS-HD.MA"):
		return 159, immersive, true
	case strings.Contains(value, "DTS-HD HRA"), strings.Contains(value, "DTS-HD.HRA"):
		return 158, immersive, true
	case strings.Contains(value, "TRUEHD"):
		return 164, immersive, true
	case strings.Contains(value, "DD+"), strings.Contains(value, "DDP"), strings.Contains(value, "E-AC-3"), strings.Contains(value, "EAC3"):
		return 161, immersive, true
	case strings.Contains(value, "DTS"):
		return 149, immersive, true
	case strings.Contains(value, "DD"), strings.Contains(value, "AC3"), strings.Contains(value, "AC-3"):
		return 150, immersive, true
	case strings.Contains(value, "FLAC"):
		return 148, immersive, true
	case strings.Contains(value, "PCM"):
		return 163, immersive, true
	case strings.Contains(value, "AAC"):
		return 151, immersive, true
	case strings.Contains(value, "OPUS"):
		return 162, immersive, true
	case strings.Contains(value, "MP3"):
		return 152, immersive, true
	case strings.Contains(value, "VORBIS"):
		return 165, immersive, true
	}
	return 155, immersive, true // Outros
}

func appendUnique(ids []int, values ...int) []int {
	for _, value := range values {
		if !containsInt(ids, value) {
			ids = append(ids, value)
		}
	}
	return ids
}

func containsInt(values []int, target int) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
