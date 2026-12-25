package regbackup

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"cfgbackup/internal/model"
	"cfgbackup/internal/reg"
)

// Options steuert den Registry-Export.
type Options struct {
	Dir         string // Zielverzeichnis (wird angelegt)
	Apps        []model.App
	OnlyMatched bool // nur Gruppen mit erkanntem Programm exportieren
	Now         time.Time
	Computer    string
}

// userKeys sind kuratierte Benutzer-Einstellungen außerhalb von HKCU\Software.
// Sie sind klein, eindeutig Nutzerkonfiguration und beim Wiederherstellen
// nützlich; alles unter HKCU\Software\Microsoft bleibt bewusst außen vor.
var userKeys = []struct {
	Display string
	Path    string
	File    string
}{
	{"User: Environment (PATH, variables)", "Environment", "user-environment"},
	{"User: Console (default values)", "Console", "user-console"},
}

// Group beschreibt eine geschriebene .reg-Datei.
type Group struct {
	Name   string   `json:"name"`
	File   string   `json:"file"`
	Path   string   `json:"path"`
	Keys   int      `json:"keys"`
	Values int      `json:"values"`
	Bytes  int64    `json:"bytes"`
	Apps   []string `json:"apps,omitempty"`
	User   bool     `json:"user,omitempty"`
}

// Summary ist das Ergebnis eines Registry-Exports.
type Summary struct {
	Groups    []Group  `json:"groups"`
	TotalKeys int      `json:"totalKeys"`
	TotalVals int      `json:"totalValues"`
	TotalSize int64    `json:"totalBytes"`
	Matched   int      `json:"matched"`
	Unmatched int      `json:"unmatched"`
	Skipped   int      `json:"skippedUnmatched"`
	Warnings  []string `json:"warnings,omitempty"`
}

type spec struct {
	display string
	path    string
	file    string
	user    bool
}

// Write exportiert die Gruppen nach Options.Dir und schreibt einen Index.
func Write(opts Options) (Summary, error) {
	var sum Summary
	if err := os.MkdirAll(opts.Dir, 0o755); err != nil {
		return sum, fmt.Errorf("create registry directory: %w", err)
	}

	specs, err := specsFor(opts)
	if err != nil {
		return sum, err
	}

	for _, sp := range specs {
		key, warnings, cerr := reg.CaptureHKCU(sp.path)
		for _, w := range warnings {
			sum.Warnings = append(sum.Warnings, "Registry: "+w)
		}
		if cerr != nil {
			sum.Warnings = append(sum.Warnings, fmt.Sprintf("Registry: %s not readable: %v", sp.path, cerr))
			continue
		}
		// Leere Zweige enthalten nichts, was man wiederherstellen könnte.
		if len(key.Values) == 0 && len(key.SubKeys) == 0 {
			continue
		}

		var apps []string
		if !sp.user {
			apps = MatchApps(sp.display, opts.Apps)
			if opts.OnlyMatched && len(apps) == 0 {
				sum.Skipped++
				continue
			}
		}

		comment := "cfgbackup: " + sp.display
		if len(apps) > 0 {
			comment += " — " + strings.Join(apps, ", ")
		} else if !sp.user {
			comment += " — no installed program matched"
		}
		target := filepath.Join(opts.Dir, sp.file+".reg")
		if werr := reg.WriteFileWithComment(target, comment, []reg.Key{key}); werr != nil {
			sum.Warnings = append(sum.Warnings, fmt.Sprintf("Registry: %s not writable: %v", target, werr))
			continue
		}

		g := Group{
			Name:   sp.display,
			File:   sp.file + ".reg",
			Path:   key.Path,
			Keys:   reg.CountKeys(key),
			Values: reg.CountValues(key),
			Bytes:  reg.Size(key),
			Apps:   apps,
			User:   sp.user,
		}
		sum.Groups = append(sum.Groups, g)
		sum.TotalKeys += g.Keys
		sum.TotalVals += g.Values
		sum.TotalSize += g.Bytes
		if sp.user {
			continue
		}
		if len(apps) > 0 {
			sum.Matched++
		} else {
			sum.Unmatched++
		}
	}

	sort.Slice(sum.Groups, func(i, j int) bool {
		return strings.ToLower(sum.Groups[i].Name) < strings.ToLower(sum.Groups[j].Name)
	})
	if err := writeIndex(opts, sum); err != nil {
		return sum, err
	}
	return sum, nil
}

func specsFor(opts Options) ([]spec, error) {
	vendors, err := ListVendors()
	if err != nil {
		return nil, err
	}
	names := FileNames(vendors)
	used := map[string]bool{}
	specs := make([]spec, 0, len(vendors)+len(userKeys))
	for _, v := range vendors {
		f := names[v]
		used[strings.ToLower(f)] = true
		specs = append(specs, spec{display: v, path: `Software\` + v, file: f})
	}
	for _, u := range userKeys {
		f := u.File
		for i := 2; used[strings.ToLower(f)]; i++ {
			f = u.File + "-" + fmt.Sprint(i)
		}
		used[strings.ToLower(f)] = true
		specs = append(specs, spec{display: u.Display, path: u.Path, file: f, user: true})
	}
	return specs, nil
}

func writeIndex(opts Options, sum Summary) error {
	var b strings.Builder
	b.WriteString("# Registry Backup (HKEY_CURRENT_USER)\n\n")
	fmt.Fprintf(&b, "Computer: **%s**  \n", opts.Computer)
	fmt.Fprintf(&b, "Created: %s  \n", opts.Now.Format("2006-01-02 15:04"))
	fmt.Fprintf(&b, "Groups: %d · Keys: %d · Values: %d · Payload: %s\n\n",
		len(sum.Groups), sum.TotalKeys, sum.TotalVals, formatBytes(sum.TotalSize))

	b.WriteString("Each file is a regular `.reg` file (UTF-16LE). Double-clicking\n")
	b.WriteString("imports it; Regedit **adds and overwrites** values, it deletes\n")
	b.WriteString("nothing. It is still worth opening and checking it first.\n\n")

	if sum.Unmatched > 0 && !opts.OnlyMatched {
		fmt.Fprintf(&b, "%d groups have no matched installed program (remnants of old\ninstallations or portable tools). They are exported anyway because they may\nbe part of the configuration.\n\n", sum.Unmatched)
	}

	b.WriteString("| File | Keys | Values | Size | Programs |\n")
	b.WriteString("|---|---:|---:|---:|---|\n")
	for _, g := range sum.Groups {
		apps := "—"
		if len(g.Apps) > 0 {
			apps = strings.Join(g.Apps, ", ")
		} else if IsGUIDName(g.Name) {
			apps = "GUID (installer/package)"
		}
		fmt.Fprintf(&b, "| [`%s`](%s) | %d | %d | %s | %s |\n",
			g.File, g.File, g.Keys, g.Values, formatBytes(g.Bytes), escapePipes(apps))
	}
	return os.WriteFile(filepath.Join(opts.Dir, "index.md"), []byte(b.String()), 0o644)
}

func escapePipes(s string) string { return strings.ReplaceAll(s, "|", `\|`) }

// formatBytes ist bewusst grob: es dient der Übersicht, nicht der Abrechnung.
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
