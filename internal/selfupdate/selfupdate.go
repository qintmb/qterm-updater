package selfupdate

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	RepoOwner      = "qintmb"
	RepoName       = "qterm-updater"
	DefaultBaseURL = "https://api.github.com"
	BinaryName     = "qterm-updater"
)

// Release describes an available GitHub release for the current OS/arch.
type Release struct {
	Version     string
	TagName     string
	Notes       string
	HTMLURL     string
	AssetName   string
	AssetURL    string
	ChecksumURL string
}

type githubRelease struct {
	TagName string        `json:"tag_name"`
	HTMLURL string        `json:"html_url"`
	Body    string        `json:"body"`
	Assets  []githubAsset `json:"assets"`
}

type githubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

// Client configures release checks and downloads.
type Client struct {
	HTTPClient *http.Client
	BaseURL    string
	GOOS       string
	GOARCH     string
}

func defaultClient() Client {
	return Client{
		HTTPClient: &http.Client{Timeout: 15 * time.Second},
		BaseURL:    DefaultBaseURL,
		GOOS:       runtime.GOOS,
		GOARCH:     runtime.GOARCH,
	}
}

// NormalizeVersion strips a leading "v" and any git-describe suffix.
func NormalizeVersion(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	if idx := strings.IndexByte(v, '-'); idx >= 0 {
		v = v[:idx]
	}
	return v
}

// IsNewer reports whether latest is strictly newer than current.
// Local "dev" builds return false so development runs do not prompt on startup.
func IsNewer(current, latest string) bool {
	cur := strings.TrimSpace(current)
	if cur == "" || cur == "dev" {
		return false
	}
	cParts, ok1 := parseSemver(cur)
	lParts, ok2 := parseSemver(latest)
	if !ok1 || !ok2 {
		return NormalizeVersion(cur) != NormalizeVersion(latest) && NormalizeVersion(latest) != ""
	}
	for i := range 3 {
		if lParts[i] > cParts[i] {
			return true
		}
		if lParts[i] < cParts[i] {
			return false
		}
	}
	return false
}

func parseSemver(v string) ([3]int, bool) {
	var out [3]int
	v = NormalizeVersion(v)
	if v == "" {
		return out, false
	}
	parts := strings.Split(v, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// AssetNameFor returns the expected release archive name for osName/archName.
func AssetNameFor(osName, archName string) string {
	return fmt.Sprintf("%s_%s_%s.tar.gz", BinaryName, osName, archName)
}

// CheckLatest checks GitHub Releases for a newer version than currentVersion.
// Returns (nil, nil) if already up to date or running a dev build.
func CheckLatest(ctx context.Context, currentVersion string) (*Release, error) {
	return defaultClient().CheckLatest(ctx, currentVersion)
}

// CheckLatest checks the configured endpoint for a newer release.
func (c Client) CheckLatest(ctx context.Context, currentVersion string) (*Release, error) {
	if strings.TrimSpace(currentVersion) == "" || strings.TrimSpace(currentVersion) == "dev" {
		return nil, nil
	}
	rel, err := c.FetchLatest(ctx)
	if err != nil {
		return nil, err
	}
	if !IsNewer(currentVersion, rel.Version) {
		return nil, nil
	}
	return rel, nil
}

// FetchLatest fetches the latest release metadata regardless of current version.
func FetchLatest(ctx context.Context) (*Release, error) {
	return defaultClient().FetchLatest(ctx)
}

// FetchLatest fetches the latest release metadata from GitHub Releases.
func (c Client) FetchLatest(ctx context.Context) (*Release, error) {
	if c.HTTPClient == nil {
		c.HTTPClient = &http.Client{Timeout: 15 * time.Second}
	}
	if c.BaseURL == "" {
		c.BaseURL = DefaultBaseURL
	}
	if c.GOOS == "" {
		c.GOOS = runtime.GOOS
	}
	if c.GOARCH == "" {
		c.GOARCH = runtime.GOARCH
	}

	url := fmt.Sprintf("%s/repos/%s/%s/releases/latest", strings.TrimRight(c.BaseURL, "/"), RepoOwner, RepoName)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", BinaryName)

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("release check failed: HTTP %d", resp.StatusCode)
	}

	var gh githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&gh); err != nil {
		return nil, err
	}

	wantAsset := AssetNameFor(c.GOOS, c.GOARCH)
	rel := &Release{
		Version:   gh.TagName,
		TagName:   gh.TagName,
		Notes:     strings.TrimSpace(gh.Body),
		HTMLURL:   gh.HTMLURL,
		AssetName: wantAsset,
	}
	for _, a := range gh.Assets {
		switch a.Name {
		case wantAsset:
			rel.AssetURL = a.BrowserDownloadURL
		case "checksums.txt":
			rel.ChecksumURL = a.BrowserDownloadURL
		}
	}
	if rel.AssetURL == "" {
		return nil, fmt.Errorf("no release asset found for %s/%s (%s)", c.GOOS, c.GOARCH, wantAsset)
	}
	return rel, nil
}

// Install downloads rel, verifies checksums if available, and replaces the
// running executable atomically.
func Install(ctx context.Context, rel *Release) error {
	return defaultClient().InstallTo(ctx, rel, "")
}

// InstallTo downloads rel and replaces targetPath (or os.Executable() when empty).
func (c Client) InstallTo(ctx context.Context, rel *Release, targetPath string) error {
	if rel == nil || rel.AssetURL == "" {
		return errors.New("missing release asset URL")
	}
	if c.HTTPClient == nil {
		c.HTTPClient = &http.Client{Timeout: 60 * time.Second}
	}
	if targetPath == "" {
		exe, err := os.Executable()
		if err != nil {
			return fmt.Errorf("locate executable: %w", err)
		}
		resolved, err := filepath.EvalSymlinks(exe)
		if err == nil {
			exe = resolved
		}
		targetPath = exe
	}

	archiveBytes, err := c.downloadBytes(ctx, rel.AssetURL)
	if err != nil {
		return fmt.Errorf("download %s: %w", rel.AssetName, err)
	}

	if rel.ChecksumURL != "" {
		checksumBytes, err := c.downloadBytes(ctx, rel.ChecksumURL)
		if err != nil {
			return fmt.Errorf("download checksums: %w", err)
		}
		wantSum, ok := parseChecksum(string(checksumBytes), rel.AssetName)
		if !ok {
			return fmt.Errorf("checksum entry missing for %s", rel.AssetName)
		}
		got := sha256.Sum256(archiveBytes)
		gotHex := hex.EncodeToString(got[:])
		if !strings.EqualFold(gotHex, wantSum) {
			return fmt.Errorf("checksum mismatch for %s: got %s, want %s", rel.AssetName, gotHex, wantSum)
		}
	}

	binBytes, err := extractBinaryFromTarGz(archiveBytes, BinaryName)
	if err != nil {
		return fmt.Errorf("extract %s: %w", BinaryName, err)
	}

	dir := filepath.Dir(targetPath)
	tmpFile, err := os.CreateTemp(dir, ".qterm-updater-update-*")
	if err != nil {
		return fmt.Errorf("write update to %s (try running with sudo or --self-update): %w", dir, err)
	}
	tmpPath := tmpFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmpFile.Write(binBytes); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if err := tmpFile.Chmod(0o755); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if err := tmpFile.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, targetPath); err != nil {
		return fmt.Errorf("replace %s: %w", targetPath, err)
	}
	cleanup = false
	return nil
}

// Restart replaces the current process with the newly installed executable.
func Restart() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return syscall.Exec(exe, os.Args, os.Environ())
}

func (c Client) downloadBytes(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", BinaryName)
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 128<<20))
}

func parseChecksum(content, filename string) (string, bool) {
	sc := bufio.NewScanner(strings.NewReader(content))
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 {
			continue
		}
		name := strings.TrimPrefix(fields[1], "*")
		name = filepath.Base(name)
		if name == filename {
			return fields[0], true
		}
	}
	return "", false
}

func extractBinaryFromTarGz(archive []byte, binaryName string) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		if filepath.Base(hdr.Name) == binaryName {
			return io.ReadAll(io.LimitReader(tr, 128<<20))
		}
	}
	return nil, fmt.Errorf("binary %q not found in archive", binaryName)
}
