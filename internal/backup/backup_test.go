package backup

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cfgbackup/internal/model"
)

func TestRunAppsOnly(t *testing.T) {
	dir := t.TempDir()
	// Eine Datei aus einem früheren Lauf muss verschwinden.
	if err := os.MkdirAll(filepath.Join(dir, "apps"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "apps", "stale.txt"), []byte("alt"), 0o644); err != nil {
		t.Fatal(err)
	}

	installed := []model.App{
		{Name: "7-Zip 26.06 (x64)", Version: "26.06", WingetID: "7zip.7zip"},
		{Name: "Microsoft .NET Runtime - 8.0.34 (x64)"},
	}
	now := time.Date(2026, 11, 25, 21, 0, 0, 0, time.UTC)
	res, err := Run(Options{
		Out:        dir,
		DoApps:     true,
		DoRegistry: false,
		Installed:  installed,
		Computer:   "TESTPC",
		Version:    "0.1.0-test",
		Now:        now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Apps.Kept != 1 || res.Apps.Skipped != 1 || res.Apps.Winget != 1 {
		t.Errorf("Summary = %+v", res.Apps)
	}

	for _, rel := range []string{
		"apps/winget-install.cmd",
		"apps/manual-install.md",
		"apps/programs.json",
		"report.md",
		"manifest.json",
		"checksums.sha256",
	} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			t.Errorf("%s fehlt: %v", rel, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "apps", "stale.txt")); !os.IsNotExist(err) {
		t.Error("alte Datei aus früherem Lauf wurde nicht entfernt")
	}

	report := mustRead(t, filepath.Join(dir, "report.md"))
	for _, want := range []string{"TESTPC", "User applications", "Skipped system components", ".NET Runtime", "HKCU\\Software\\Microsoft"} {
		if !strings.Contains(report, want) {
			t.Errorf("Report enthält %q nicht", want)
		}
	}

	var manifest struct {
		Tool      string         `json:"tool"`
		Computer  string         `json:"computer"`
		Software  map[string]int `json:"software"`
		Options   map[string]any `json:"options"`
		FileCount int            `json:"fileCount"`
	}
	if err := json.Unmarshal([]byte(mustRead(t, filepath.Join(dir, "manifest.json"))), &manifest); err != nil {
		t.Fatalf("manifest.json: %v", err)
	}
	if manifest.Computer != "TESTPC" || manifest.Software["kept"] != 1 || manifest.Software["skipped"] != 1 {
		t.Errorf("Manifest = %+v", manifest)
	}
	if manifest.Options["registry"] != false || manifest.Options["apps"] != true {
		t.Errorf("Optionen = %v", manifest.Options)
	}
	if manifest.FileCount != 5 {
		t.Errorf("fileCount = %d, erwartet 5 (3× apps/*, report.md, manifest.json)", manifest.FileCount)
	}

	checks := mustRead(t, filepath.Join(dir, "checksums.sha256"))
	if strings.Contains(checks, "checksums.sha256") {
		t.Error("Prüfsummendatei darf sich nicht selbst enthalten")
	}
	data, err := os.ReadFile(filepath.Join(dir, "apps", "winget-install.cmd"))
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("%x  apps/winget-install.cmd", sha256.Sum256(data))
	if !strings.Contains(checks, want) {
		t.Errorf("Prüfsumme für winget-install.cmd fehlt oder ist falsch")
	}
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
