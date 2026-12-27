package selfupdate

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestIsNewer(t *testing.T) {
	cases := []struct {
		cur, latest string
		want        bool
	}{
		{"dev", "v0.1.0", false},
		{"", "v0.1.0", false},
		{"v0.1.0", "v0.1.0", false},
		{"v0.1.0", "v0.1.1", true},
		{"0.1.0", "v0.2.0", true},
		{"v1.0.0", "v0.9.9", false},
	}
	for _, tc := range cases {
		if got := IsNewer(tc.cur, tc.latest); got != tc.want {
			t.Errorf("IsNewer(%q, %q) = %v, want %v", tc.cur, tc.latest, got, tc.want)
		}
	}
}

func TestCheckLatestAndInstallTo(t *testing.T) {
	const wantBinary = "#!/bin/sh\necho new-version\n"
	var tarBuf bytes.Buffer
	gz := gzip.NewWriter(&tarBuf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{
		Name: BinaryName,
		Mode: 0o755,
		Size: int64(len(wantBinary)),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(wantBinary)); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	archive := tarBuf.Bytes()
	sum := sha256.Sum256(archive)
	assetName := AssetNameFor("darwin", "arm64")
	checksums := fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), assetName)

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/qintmb/qterm-updater/releases/latest":
			_ = json.NewEncoder(w).Encode(githubRelease{
				TagName: "v0.2.0",
				Body:    "Added auto-update",
				Assets: []githubAsset{
					{Name: assetName, BrowserDownloadURL: srv.URL + "/download/" + assetName},
					{Name: "checksums.txt", BrowserDownloadURL: srv.URL + "/download/checksums.txt"},
				},
			})
		case "/download/" + assetName:
			_, _ = w.Write(archive)
		case "/download/checksums.txt":
			_, _ = w.Write([]byte(checksums))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := Client{
		HTTPClient: srv.Client(),
		BaseURL:    srv.URL,
		GOOS:       "darwin",
		GOARCH:     "arm64",
	}

	rel, err := client.CheckLatest(context.Background(), "v0.1.0")
	if err != nil {
		t.Fatalf("CheckLatest error: %v", err)
	}
	if rel == nil || rel.Version != "v0.2.0" {
		t.Fatalf("rel = %+v, want v0.2.0", rel)
	}

	target := filepath.Join(t.TempDir(), BinaryName)
	if err := os.WriteFile(target, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := client.InstallTo(context.Background(), rel, target); err != nil {
		t.Fatalf("InstallTo error: %v", err)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != wantBinary {
		t.Fatalf("installed binary = %q, want %q", string(got), wantBinary)
	}
}
