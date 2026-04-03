package cli

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type ToolMeta struct {
	Slug        string `json:"slug"`
	Version     string `json:"version"`
	Port        int    `json:"port"`
	DataDir     string `json:"data_dir"`
	PID         int    `json:"pid,omitempty"`
	InstalledAt string `json:"installed_at"`
	BinaryPath  string `json:"binary_path"`
}

func ToolMetaPath(slug string) string {
	return filepath.Join(ConfigDir(), "tools", slug+".json")
}

func LoadToolMeta(slug string) (*ToolMeta, error) {
	data, err := os.ReadFile(ToolMetaPath(slug))
	if err != nil {
		return nil, err
	}
	var meta ToolMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		return nil, err
	}
	return &meta, nil
}

func SaveToolMeta(meta *ToolMeta) error {
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(ToolMetaPath(meta.Slug), data, 0644)
}

func IsInstalled(slug string) bool {
	_, err := os.Stat(ToolMetaPath(slug))
	return err == nil
}

func InstalledTools() ([]ToolMeta, error) {
	dir := filepath.Join(ConfigDir(), "tools")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var tools []ToolMeta
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		slug := strings.TrimSuffix(e.Name(), ".json")
		meta, err := LoadToolMeta(slug)
		if err != nil {
			continue
		}
		tools = append(tools, *meta)
	}
	return tools, nil
}

type GitHubRelease struct {
	TagName string        `json:"tag_name"`
	Assets  []GitHubAsset `json:"assets"`
}

type GitHubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

func Install(slug string, cfg *Config) error {
	info, ok := LookupTool(slug)
	if !ok {
		return fmt.Errorf("unknown tool: %s (use 'stockyard list' to see available tools)", slug)
	}

	if IsInstalled(slug) {
		fmt.Printf("  %s is already installed. Use 'stockyard update %s' to update.\n", slug, slug)
		return nil
	}

	if err := EnsureDirs(); err != nil {
		return err
	}

	fmt.Printf("  Installing %s...\n", info.Name)

	// Fetch latest release from GitHub
	repoURL := fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", info.Repo)
	resp, err := http.Get(repoURL)
	if err != nil {
		return fmt.Errorf("fetching release info: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == 404 {
		return fmt.Errorf("no releases found for %s", info.Repo)
	}
	if resp.StatusCode != 200 {
		return fmt.Errorf("GitHub API returned %d for %s", resp.StatusCode, info.Repo)
	}

	var release GitHubRelease
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return fmt.Errorf("parsing release: %w", err)
	}

	// Find matching asset for OS/arch
	osName := runtime.GOOS
	archName := runtime.GOARCH
	// Map arch names
	archAlt := archName
	if archName == "amd64" {
		archAlt = "x86_64"
	} else if archName == "arm64" {
		archAlt = "aarch64"
	}

	var downloadURL string
	binaryName := fmt.Sprintf("stockyard-%s", slug)

	for _, asset := range release.Assets {
		name := strings.ToLower(asset.Name)
		hasOS := strings.Contains(name, osName) || (osName == "darwin" && strings.Contains(name, "macos"))
		hasArch := strings.Contains(name, archName) || strings.Contains(name, strings.ToLower(archAlt))
		if hasOS && hasArch {
			downloadURL = asset.BrowserDownloadURL
			break
		}
	}

	if downloadURL == "" {
		// Try just the binary name without OS/arch (some repos may have a single binary)
		for _, asset := range release.Assets {
			if strings.Contains(asset.Name, binaryName) {
				downloadURL = asset.BrowserDownloadURL
				break
			}
		}
	}

	if downloadURL == "" {
		return fmt.Errorf("no binary found for %s/%s in release %s (available: %s)",
			osName, archName, release.TagName, assetNames(release.Assets))
	}

	// Download binary
	fmt.Printf("  Downloading %s %s...\n", info.Name, release.TagName)
	binPath := filepath.Join(cfg.BinDir, binaryName)

	if strings.HasSuffix(downloadURL, ".tar.gz") || strings.HasSuffix(downloadURL, ".tgz") {
		// Download and extract from tar.gz
		if err := downloadAndExtractTarGz(downloadURL, binPath, binaryName); err != nil {
			return fmt.Errorf("downloading: %w", err)
		}
	} else {
		// Direct binary download
		if err := downloadFile(downloadURL, binPath); err != nil {
			return fmt.Errorf("downloading: %w", err)
		}
	}

	// Make executable
	if err := os.Chmod(binPath, 0755); err != nil {
		return fmt.Errorf("chmod: %w", err)
	}

	// Determine port
	port := info.DefaultPort
	if tc, ok := cfg.Tools[slug]; ok && tc.Port > 0 {
		port = tc.Port
	}
	if port == 0 {
		port = allocatePort(cfg)
	}

	// Create data directory
	dataDir := filepath.Join(cfg.DataDir, slug)
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		return fmt.Errorf("creating data dir: %w", err)
	}

	// Save metadata
	meta := &ToolMeta{
		Slug:        slug,
		Version:     release.TagName,
		Port:        port,
		DataDir:     dataDir,
		InstalledAt: time.Now().Format(time.RFC3339),
		BinaryPath:  binPath,
	}
	if err := SaveToolMeta(meta); err != nil {
		return fmt.Errorf("saving metadata: %w", err)
	}

	// Update config
	cfg.Tools[slug] = ToolConfig{Port: port}
	if err := SaveConfig(cfg); err != nil {
		return fmt.Errorf("saving config: %w", err)
	}

	fmt.Printf("  ✓ Installed %s %s (port %d)\n", info.Name, release.TagName, port)
	return nil
}

func Uninstall(slug string, cfg *Config) error {
	if !IsInstalled(slug) {
		return fmt.Errorf("%s is not installed", slug)
	}

	// Stop if running
	_ = Stop(slug)

	meta, err := LoadToolMeta(slug)
	if err == nil {
		// Remove binary
		os.Remove(meta.BinaryPath)
	}

	// Remove metadata
	os.Remove(ToolMetaPath(slug))

	// Remove from config
	delete(cfg.Tools, slug)
	SaveConfig(cfg)

	fmt.Printf("  ✓ Uninstalled %s\n", slug)
	return nil
}

func Update(slug string, cfg *Config) error {
	if !IsInstalled(slug) {
		return fmt.Errorf("%s is not installed (use 'stockyard install %s')", slug, slug)
	}

	wasRunning := IsRunning(slug)
	if wasRunning {
		fmt.Printf("  Stopping %s for update...\n", slug)
		Stop(slug)
	}

	// Remove metadata so install doesn't skip
	os.Remove(ToolMetaPath(slug))

	if err := Install(slug, cfg); err != nil {
		return err
	}

	if wasRunning {
		fmt.Printf("  Restarting %s...\n", slug)
		return Start(slug, cfg)
	}
	return nil
}

func downloadFile(url, dest string) error {
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return fmt.Errorf("HTTP %d downloading %s", resp.StatusCode, url)
	}

	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, resp.Body)
	return err
}

func downloadAndExtractTarGz(url, destPath, binaryName string) error {
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return fmt.Errorf("HTTP %d downloading %s", resp.StatusCode, url)
	}

	gzr, err := gzip.NewReader(resp.Body)
	if err != nil {
		return fmt.Errorf("opening gzip: %w", err)
	}
	defer gzr.Close()

	tr := tar.NewReader(gzr)

	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("reading tar: %w", err)
		}

		// Look for the binary — it's either the exact name, or ends with the binary name
		name := filepath.Base(hdr.Name)
		if name == binaryName || strings.HasPrefix(name, binaryName) {
			if hdr.Typeflag != tar.TypeReg {
				continue
			}
			out, err := os.Create(destPath)
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, tr); err != nil {
				out.Close()
				return err
			}
			out.Close()
			return nil
		}
	}

	// If we didn't find the exact name, try again — extract the first executable-looking file
	// This handles cases where the binary name inside the archive doesn't match exactly
	return fmt.Errorf("binary %s not found in archive", binaryName)
}

func allocatePort(cfg *Config) int {
	used := make(map[int]bool)
	for _, tc := range cfg.Tools {
		used[tc.Port] = true
	}
	for _, t := range catalog {
		used[t.DefaultPort] = true
	}

	port := cfg.PortStart
	for used[port] {
		port++
	}
	return port
}

func assetNames(assets []GitHubAsset) string {
	names := make([]string, len(assets))
	for i, a := range assets {
		names[i] = a.Name
	}
	return strings.Join(names, ", ")
}
