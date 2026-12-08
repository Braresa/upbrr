// Copyright (c) 2025-2026, Audionut and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package asc

import (
	"context"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/autobrr/go-torrent/bencode"
	"github.com/autobrr/go-torrent/metainfo"

	"github.com/autobrr/upbrr/internal/trackers/impl/commonhttp"
	"github.com/autobrr/upbrr/internal/trackers/submission"
	"github.com/autobrr/upbrr/pkg/api"
)

// acceptedUploadFields is the set the API accepted on 2026-12-07. Any other
// field makes POST /api/v1/torrents fail with api/unknown-field.
var acceptedUploadFields = []string{
	"category_id", "year", "torrent", "imdb_id", "tmdb_code", "title_id", "name", "name_complement", "mediainfo",
	"bdinfo", "description", "attribute_ids[]", "screenshots[]", "cover", "cover_path", "screenshot_paths[]", "width",
	"height", "anonymous", "personal_release", "internal", "send_to_staff", "staff_note", "slot_reason", "scene_source",
	"scene_id",
}

func ranSubject() api.UploadSubject {
	return api.UploadSubject{
		Identity: api.ExternalIdentity{
			IMDBID:   89881,
			TMDBID:   11645,
			Category: api.CanonicalCategoryMovie,
		},
		Release:           api.ReleaseInfo{Year: 1985},
		Type:              "REMUX",
		Container:         "mkv",
		VideoCodec:        "HEVC",
		HDR:               "DV HDR",
		Audio:             "DTS-HD MA 5.1",
		AudioLanguages:    []string{"Portuguese", "Japanese"},
		SubtitleLanguages: []string{"Portuguese"},
		ProviderMetadata:  api.SourceScopedMetadata{TMDB: &api.TMDBMetadata{GenreIDs: "28,18,10752"}},
	}
}

func TestUploadFieldsUseOnlyAcceptedNames(t *testing.T) {
	fields, err := uploadFields(ranSubject(), uploadOptions{mediaInfo: "General\nComplete name : Ran.mkv"})
	if err != nil {
		t.Fatalf("uploadFields: %v", err)
	}
	for name := range fields {
		if !slices.Contains(acceptedUploadFields, name) {
			t.Fatalf("field %q is not accepted by the ASC API", name)
		}
	}
	want := map[string][]string{
		"category_id":      {"4"},
		"year":             {"1985"},
		"imdb_id":          {"tt0089881"},
		"mediainfo":        {"General\nComplete name : Ran.mkv"},
		"anonymous":        {"0"},
		"personal_release": {"0"},
		"attribute_ids[]":  {"205", "231", "210", "28", "31", "534", "253", "92", "185", "260", "261", "159"},
	}
	for name, values := range want {
		if !slices.Equal(fields[name], values) {
			t.Fatalf("%s = %v, want %v", name, fields[name], values)
		}
	}
	if _, ok := fields["tmdb_code"]; ok {
		t.Fatal("tmdb_code sent although the IMDb id identifies the title")
	}
}

func TestUploadFieldsForSeriesAndFlags(t *testing.T) {
	meta := ranSubject()
	meta.Identity.Category = api.CanonicalCategoryTV
	fields, err := uploadFields(meta, uploadOptions{
		mediaInfo:       "General",
		anonymous:       true,
		personalRelease: true,
		bdInfo:          "DISC INFO",
	})
	if err != nil {
		t.Fatalf("uploadFields: %v", err)
	}
	if fields["category_id"][0] != "3" || fields["anonymous"][0] != "1" || fields["personal_release"][0] != "1" || fields["bdinfo"][0] != "DISC INFO" {
		t.Fatalf("fields = %v", fields)
	}
}

func TestUploadFieldsRequireIMDbYearAndMediaInfo(t *testing.T) {
	cases := map[string]func(*api.UploadSubject, *uploadOptions){
		"no imdb":      func(m *api.UploadSubject, _ *uploadOptions) { m.Identity.IMDBID = 0 },
		"no year":      func(m *api.UploadSubject, _ *uploadOptions) { m.Release.Year = 0 },
		"no mediainfo": func(_ *api.UploadSubject, o *uploadOptions) { o.mediaInfo = " " },
		"no category":  func(m *api.UploadSubject, _ *uploadOptions) { m.Identity.Category = api.CanonicalCategoryUnknown },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			meta, options := ranSubject(), uploadOptions{mediaInfo: "General"}
			mutate(&meta, &options)
			if _, err := uploadFields(meta, options); err == nil {
				t.Fatal("uploadFields accepted an incomplete upload")
			}
		})
	}
}

func TestSubmitSendsMultipartWithBearerAndReadsTheTorrentID(t *testing.T) {
	dir := t.TempDir()
	torrent := filepath.Join(dir, "release.torrent")
	shot := filepath.Join(dir, "01.png")
	for path, content := range map[string]string{torrent: "d4:infoe", shot: "\x89PNG"} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var gotAuth string
	var gotFiles, gotAttributes []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		_, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		reader := multipart.NewReader(r.Body, params["boundary"])
		for {
			part, err := reader.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Errorf("read part: %v", err)
				return
			}
			if part.FileName() != "" {
				gotFiles = append(gotFiles, part.FormName()+"="+part.FileName())
			} else if part.FormName() == "attribute_ids[]" {
				value, _ := io.ReadAll(part)
				gotAttributes = append(gotAttributes, string(value))
			}
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"data":{"id":91234,"details_url":"https://amigos-share.club/torrents/91234"}}`))
	}))
	defer server.Close()

	body, contentType, err := commonhttp.BuildMultipartPayloadMulti(
		map[string][]string{"category_id": {"4"}, "attribute_ids[]": {"28", "31"}},
		uploadFiles(torrent, []string{shot}, &commonhttp.FileField{
			FieldName: "cover",
			FileName:  "cover.jpg",
			Content:   []byte("jpg"),
		}),
	)
	if err != nil {
		t.Fatal(err)
	}
	result, err := submitUpload(context.Background(), server.Client(), server.URL+"/api/v1/torrents", "secret", body, contentType)
	if err != nil {
		t.Fatalf("submitUpload: %v", err)
	}
	if gotAuth != "Bearer secret" {
		t.Fatalf("auth = %q", gotAuth)
	}
	if !slices.Equal(gotFiles, []string{"torrent=release.torrent", "screenshots[]=01.png", "cover=cover.jpg"}) {
		t.Fatalf("files = %v", gotFiles)
	}
	if !slices.Equal(gotAttributes, []string{"28", "31"}) {
		t.Fatalf("attribute_ids[] = %v", gotAttributes)
	}
	if result.id != "91234" || result.url != "https://amigos-share.club/torrents/91234" {
		t.Fatalf("result = %#v", result)
	}
}

func TestSubmitReportsFieldErrorsFromTheAPI(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"type":"tag:amigos-share.club,2026:api/invalid-input","title":"Dados inválidos","status":422,"detail":"Os dados enviados são inválidos.","errors":{"mediainfo":["Não parece um relatório do MediaInfo. Copie o texto completo, começando por \"General\"."]}}`))
	}))
	defer server.Close()

	_, err := submitUpload(context.Background(), server.Client(), server.URL, "secret", []byte("x"), "multipart/form-data; boundary=x")
	if err == nil || !strings.Contains(err.Error(), "mediainfo: Não parece um relatório do MediaInfo") {
		t.Fatalf("err = %v", err)
	}
}

func TestSubmitAcceptsTopLevelIDAndDerivesTheLink(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"id":"777"}`))
	}))
	defer server.Close()
	result, err := submitUpload(context.Background(), server.Client(), server.URL, "secret", []byte("x"), "multipart/form-data; boundary=x")
	if err != nil {
		t.Fatalf("submitUpload: %v", err)
	}
	if result.id != "777" || result.url != baseURL+"/torrents/777" {
		t.Fatalf("result = %#v", result)
	}
}

func TestSubmitMarksClientErrorsAsRejected(t *testing.T) {
	long := strings.Repeat("Renomeie o arquivo, gere o .torrent de novo e envie. ", 200)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"type":"tag:amigos-share.club,2026:api/invalid-input","title":"Dados inválidos","status":422,"errors":{"release.name":["O vídeo do torrent se chama X.mkv. ` + long + `"]}}`))
	}))
	defer server.Close()
	_, err := submitUpload(context.Background(), server.Client(), server.URL, "secret", []byte("x"), "multipart/form-data; boundary=x")
	if submission.OutcomeOf(err) != submission.Rejected {
		t.Fatalf("outcome = %v, want Rejected: %v", submission.OutcomeOf(err), err)
	}
	if !strings.Contains(err.Error(), "release.name: O vídeo do torrent se chama X.mkv") {
		t.Fatalf("err = %.200s", err)
	}
}

func TestSubmitLeavesServerErrorsUncertain(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer server.Close()
	_, err := submitUpload(context.Background(), server.Client(), server.URL, "secret", []byte("x"), "multipart/form-data; boundary=x")
	if err == nil || submission.OutcomeOf(err) == submission.Rejected {
		t.Fatalf("outcome = %v: %v", submission.OutcomeOf(err), err)
	}
}

func TestTorrentNameMustMatchTheReleaseName(t *testing.T) {
	const name = "Ran.1985.2160p.UHD.BluRay.REMUX.DV.HDR.HEVC.DTS-HD.MA5.1-LUMiERE.DUAL-BRAESA"
	cases := []struct {
		inTorrent string
		multi     bool
		blocked   bool
	}{
		{name + ".mkv", false, false},
		{strings.ToLower(name) + ".mkv", false, false},
		{"Ran.1985.UHD.BluRay.REMUX.2160p.DDP-5.1-LUMiERE.mkv", false, true},
		{name, true, false},
		{"Ran.1985.UHD.BluRay.REMUX-LUMiERE", true, true},
	}
	for _, test := range cases {
		info := metainfo.Info{
			PieceLength: 16 * 1024,
			Pieces:      make([]byte, 20),
			Name:        test.inTorrent,
			Length:      4,
		}
		if test.multi {
			info.Length = 0
			info.Files = []metainfo.FileInfo{{Length: 4, Path: []string{"a.mkv"}}}
		}
		infoBytes, err := bencode.Marshal(info)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "asc.torrent")
		file, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := (&metainfo.MetaInfo{InfoBytes: infoBytes}).Write(file); err != nil {
			t.Fatal(err)
		}
		_ = file.Close()
		reason := torrentNameMismatch(path, name)
		if (reason != "") != test.blocked {
			t.Fatalf("%s: reason = %q, blocked want %t", test.inTorrent, reason, test.blocked)
		}
		if test.blocked && !strings.Contains(reason, name) {
			t.Fatalf("reason does not tell the expected name: %q", reason)
		}
	}
}
