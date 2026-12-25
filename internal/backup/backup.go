// Package backup führt die beiden Exporte (Registry und Programmlisten) zu
// einem Verzeichnis zusammen und schreibt Report, Manifest und Prüfsummen.
package backup

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"cfgbackup/internal/apps"
	"cfgbackup/internal/mapping"
	"cfgbackup/internal/model"
	"cfgbackup/internal/regbackup"
)

// Options steuert einen Backup-Lauf.
type Options struct {
	Out                 string
	DoRegistry          bool
	DoApps              bool
	OnlyMatchedRegistry bool
	Installed           []model.App
	Table               *mapping.Table
	Computer            string
	Version             string
	Now                 time.Time
	Warnings            []string
}

// Result fasst einen Lauf zusammen.
type Result struct {
	Out       string
	Apps      apps.Summary
	Registry  regbackup.Summary
	Warnings  []string
	FileCount int
}

// Run schreibt das komplette Backup. Vorhandene, verwaltete Unterverzeichnisse
// werden ersetzt, damit keine Dateien eines älteren Laufs stehen bleiben.
func Run(opts Options) (*Result, error) {
	if err := os.MkdirAll(opts.Out, 0o755); err != nil {
		return nil, fmt.Errorf("create output directory: %w", err)
	}
	res := &Result{Out: opts.Out, Warnings: append([]string(nil), opts.Warnings...)}

	var appRes apps.Result
	if opts.DoApps {
		dir := filepath.Join(opts.Out, "apps")
		if err := resetDir(dir); err != nil {
			return nil, err
		}
		appRes = apps.Build(opts.Installed, opts.Table)
		sum, err := apps.Write(appRes, apps.WriteOptions{
			Dir:      dir,
			Computer: opts.Computer,
			Now:      opts.Now,
			Version:  opts.Version,
		})
		if err != nil {
			return nil, err
		}
		res.Apps = sum
	}

	if opts.DoRegistry {
		dir := filepath.Join(opts.Out, "registry")
		if err := resetDir(dir); err != nil {
			return nil, err
		}
		sum, err := regbackup.Write(regbackup.Options{
			Dir:         dir,
			Apps:        opts.Installed,
			OnlyMatched: opts.OnlyMatchedRegistry,
			Now:         opts.Now,
			Computer:    opts.Computer,
		})
		if err != nil {
			return nil, err
		}
		res.Registry = sum
		res.Warnings = append(res.Warnings, sum.Warnings...)
	}

	if err := writeReport(opts, res, appRes); err != nil {
		return nil, err
	}
	// Die Dateizahl muss im Manifest stehen, also vorher zählen. Das Manifest
	// selbst zählt mit; checksums.sha256 entsteht danach und zählt nicht.
	n, err := countFiles(opts.Out)
	if err != nil {
		return nil, err
	}
	res.FileCount = n + 1
	if err := writeManifest(opts, res); err != nil {
		return nil, err
	}
	if _, err := writeChecksums(opts.Out); err != nil {
		return nil, err
	}
	return res, nil
}

// countFiles zählt die Dateien eines Laufs. Manifest und Prüfsummen bleiben
// außen vor: das Manifest zählt sich selbst, checksums.sha256 steht in keiner
// Prüfsumme.
func countFiles(dir string) (int, error) {
	n := 0
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, rerr := filepath.Rel(dir, path)
		if rerr != nil {
			return rerr
		}
		switch filepath.ToSlash(rel) {
		case "manifest.json", "checksums.sha256":
			return nil
		}
		n++
		return nil
	})
	return n, err
}

func resetDir(dir string) error {
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("clean up %s: %w", dir, err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	return nil
}

func writeReport(opts Options, res *Result, appRes apps.Result) error {
	var b strings.Builder
	b.WriteString("# Config backup\n\n")
	fmt.Fprintf(&b, "Computer: **%s**  \n", opts.Computer)
	fmt.Fprintf(&b, "Created: %s with cfgbackup %s  \n", opts.Now.Format("2006-01-02 15:04"), opts.Version)
	fmt.Fprintf(&b, "Target: `%s`\n\n", opts.Out)

	b.WriteString("## Software\n\n")
	fmt.Fprintf(&b, "| | Count |\n|---|---:|\n")
	fmt.Fprintf(&b, "| Captured entries | %d |\n", len(opts.Installed))
	fmt.Fprintf(&b, "| User applications | %d |\n", res.Apps.Kept)
	fmt.Fprintf(&b, "| Skipped (system/runtime/driver) | %d |\n", res.Apps.Skipped)
	fmt.Fprintf(&b, "| of which winget | %d |\n", res.Apps.Winget)
	fmt.Fprintf(&b, "| of which Microsoft Store | %d |\n", res.Apps.Store)
	fmt.Fprintf(&b, "| of which Steam | %d |\n", res.Apps.Steam)
	fmt.Fprintf(&b, "| of which manual (link) | %d |\n", res.Apps.Manual)
	fmt.Fprintf(&b, "| of which without source | %d |\n\n", res.Apps.Unknown)

	if opts.DoApps {
		b.WriteString("Files: [`apps/winget-install.cmd`](apps/winget-install.cmd) · ")
		b.WriteString("[`apps/manual-install.md`](apps/manual-install.md) · ")
		b.WriteString("[`apps/programs.json`](apps/programs.json)\n\n")
	}

	if opts.DoRegistry {
		b.WriteString("## Registry (HKEY_CURRENT_USER)\n\n")
		fmt.Fprintf(&b, "| | Count |\n|---|---:|\n")
		fmt.Fprintf(&b, "| Groups (files) | %d |\n", len(res.Registry.Groups))
		fmt.Fprintf(&b, "| Keys | %d |\n", res.Registry.TotalKeys)
		fmt.Fprintf(&b, "| Values | %d |\n", res.Registry.TotalVals)
		fmt.Fprintf(&b, "| Payload | %s |\n", formatBytes(res.Registry.TotalSize))
		fmt.Fprintf(&b, "| Matched to a program | %d |\n", res.Registry.Matched)
		fmt.Fprintf(&b, "| Without a matched program | %d |\n\n", res.Registry.Unmatched)
		b.WriteString("Overview: [`registry/index.md`](registry/index.md). Import with a double-click;\n")
		b.WriteString("Regedit adds values and deletes nothing.\n\n")
	}

	if len(res.Warnings) > 0 {
		b.WriteString("## Warnings\n\n")
		seen := map[string]bool{}
		for _, w := range res.Warnings {
			w = strings.TrimSpace(w)
			if w == "" || seen[w] {
				continue
			}
			seen[w] = true
			fmt.Fprintf(&b, "- %s\n", w)
		}
		b.WriteString("\n")
	}

	if opts.DoApps && len(appRes.Skipped) > 0 {
		b.WriteString("## Skipped system components\n\n")
		b.WriteString("These entries are not restored; Windows or the installers\n")
		b.WriteString("provide them anyway.\n\n")
		b.WriteString("| Program | Reason |\n|---|---|\n")
		for _, s := range appRes.Skipped {
			fmt.Fprintf(&b, "| %s | %s |\n", mdCell(s.Name), mdCell(s.Reason))
		}
		b.WriteString("\n")
	}

	b.WriteString("## What is not included\n\n")
	b.WriteString("- **Files and save games** — that is what the separate file backup is for.\n")
	b.WriteString("- **HKCU\\Software\\Microsoft** (Explorer, Office, Windows apps) — managed by\n")
	b.WriteString("  Windows; an import would be risky and would overwrite system configuration.\n")
	b.WriteString("- **HKLM** and all machine settings — not part of this backup.\n")
	b.WriteString("- **Passwords/tokens** — live in app files (e.g. browser profiles) and\n")
	b.WriteString("  are deliberately not part of the registry export.\n")

	return atomicWrite(filepath.Join(opts.Out, "report.md"), []byte(b.String()))
}

func writeManifest(opts Options, res *Result) error {
	doc := struct {
		Tool      string         `json:"tool"`
		Schema    int            `json:"schema"`
		Computer  string         `json:"computer"`
		Created   string         `json:"created"`
		Options   map[string]any `json:"options"`
		Software  map[string]int `json:"software"`
		Registry  map[string]any `json:"registry"`
		FileCount int            `json:"fileCount"`
	}{
		Tool:     "cfgbackup " + opts.Version,
		Schema:   1,
		Computer: opts.Computer,
		Created:  opts.Now.Format(time.RFC3339),
		Options: map[string]any{
			"registry":            opts.DoRegistry,
			"apps":                opts.DoApps,
			"onlyMatchedRegistry": opts.OnlyMatchedRegistry,
		},
		Software: map[string]int{
			"installed": len(opts.Installed),
			"kept":      res.Apps.Kept,
			"skipped":   res.Apps.Skipped,
			"winget":    res.Apps.Winget,
			"store":     res.Apps.Store,
			"steam":     res.Apps.Steam,
			"manual":    res.Apps.Manual,
			"unknown":   res.Apps.Unknown,
		},
		Registry: map[string]any{
			"groups":    len(res.Registry.Groups),
			"keys":      res.Registry.TotalKeys,
			"values":    res.Registry.TotalVals,
			"bytes":     res.Registry.TotalSize,
			"matched":   res.Registry.Matched,
			"unmatched": res.Registry.Unmatched,
		},
		FileCount: res.FileCount,
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(filepath.Join(opts.Out, "manifest.json"), append(data, '\n'))
}

// writeChecksums schreibt SHA-256-Prüfsummen aller erzeugten Dateien.
func writeChecksums(dir string) (int, error) {
	var files []string
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, rerr := filepath.Rel(dir, path)
		if rerr != nil {
			return rerr
		}
		rel = filepath.ToSlash(rel)
		if rel == "checksums.sha256" {
			return nil
		}
		files = append(files, rel)
		return nil
	})
	if err != nil {
		return 0, err
	}
	sort.Strings(files)

	var b strings.Builder
	for _, rel := range files {
		data, rerr := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if rerr != nil {
			return 0, rerr
		}
		sum := sha256.Sum256(data)
		fmt.Fprintf(&b, "%x  %s\n", sum, rel)
	}
	if err := atomicWrite(filepath.Join(dir, "checksums.sha256"), []byte(b.String())); err != nil {
		return 0, err
	}
	return len(files), nil
}

func formatBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

func mdCell(s string) string {
	s = strings.ReplaceAll(s, "|", `\|`)
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r", " "), "\n", " ")
}

func atomicWrite(path string, data []byte) error {
	part := path + ".part"
	if err := os.WriteFile(part, data, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := os.Rename(part, path); err != nil {
		return fmt.Errorf("rename %s: %w", path, err)
	}
	return nil
}
