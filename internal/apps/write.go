package apps

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// WriteOptions steuert Dateinamen und Kopfzeilen.
type WriteOptions struct {
	Dir      string
	Computer string
	Now      time.Time
	Version  string
}

// Summary zählt die geschriebenen Listen.
type Summary struct {
	Kept, Skipped        int
	Winget, Store, Steam int
	Manual, Unknown      int
}

// Write erzeugt winget-install.cmd, manual-install.md und programs.json.
func Write(res Result, opts WriteOptions) (Summary, error) {
	sum := Summary{Kept: len(res.Items), Skipped: len(res.Skipped)}
	for _, it := range res.Items {
		switch it.Kind {
		case Winget:
			sum.Winget++
		case Store:
			sum.Store++
		case Steam:
			sum.Steam++
		case Manual:
			sum.Manual++
		default:
			sum.Unknown++
		}
	}

	if err := os.MkdirAll(opts.Dir, 0o755); err != nil {
		return sum, fmt.Errorf("create apps directory: %w", err)
	}
	if err := atomicWrite(filepath.Join(opts.Dir, "winget-install.cmd"), []byte(cmdText(res, opts))); err != nil {
		return sum, err
	}
	if err := atomicWrite(filepath.Join(opts.Dir, "manual-install.md"), []byte(markdownText(res, opts))); err != nil {
		return sum, err
	}
	data, err := jsonText(res, opts)
	if err != nil {
		return sum, err
	}
	if err := atomicWrite(filepath.Join(opts.Dir, "programs.json"), data); err != nil {
		return sum, err
	}
	return sum, nil
}

// cmdText erzeugt die winget-Stapeldatei. Bewusst reines ASCII und CRLF: so
// verarbeitet cmd.exe sie unabhängig von der Codepage.
func cmdText(res Result, opts WriteOptions) string {
	ids := uniqueWingetIDs(res.Items)

	var b strings.Builder
	b.WriteString("@echo off\r\n")
	b.WriteString("setlocal\r\n")
	b.WriteString("chcp 65001 >nul\r\n")
	b.WriteString("title cfgbackup - winget restore\r\n")
	fmt.Fprintf(&b, "rem Generated %s by cfgbackup %s.\r\n", opts.Now.Format("2006-01-02 15:04"), opts.Version)
	fmt.Fprintf(&b, "rem %d winget package(s); already installed packages are skipped.\r\n", len(ids))
	b.WriteString("rem Review this file before running it.\r\n\r\n")
	b.WriteString("set \"FAILED=0\"\r\n\r\n")

	if len(ids) == 0 {
		b.WriteString("echo No winget packages in this backup.\r\n")
	} else {
		for _, id := range ids {
			fmt.Fprintf(&b, "call :install \"%s\"\r\n", id)
		}
	}

	b.WriteString("\r\n")
	b.WriteString("echo.\r\n")
	b.WriteString("if \"%FAILED%\"==\"0\" (\r\n")
	b.WriteString("    echo Done: all winget packages are installed or were already present.\r\n")
	b.WriteString(") else (\r\n")
	b.WriteString("    echo %FAILED% package^(s^) failed - check the messages above.\r\n")
	b.WriteString(")\r\n")
	b.WriteString("if not defined CFGBACKUP_NO_PAUSE pause\r\n")
	b.WriteString("exit /b %FAILED%\r\n")
	b.WriteString("\r\n")
	b.WriteString(":install\r\n")
	// Die Vorprüfung muss auf "genau 0" lauten, nicht auf "errorlevel 1":
	// winget meldet "nicht gefunden" mit -1978335212, und dieser Wert ist
	// kleiner als 1. "if errorlevel 1" und "if not errorlevel 1" wären damit
	// beide falsch — das Skript würde jedes Paket überspringen und trotzdem
	// Erfolg melden. %errorlevel% wird hier Zeile für Zeile expandiert, also
	// erst nachdem winget gelaufen ist.
	b.WriteString("winget list --id %~1 -e --accept-source-agreements --disable-interactivity >nul 2>&1\r\n")
	b.WriteString("if %errorlevel% equ 0 (\r\n")
	b.WriteString("    echo [skip]    %~1\r\n")
	b.WriteString("    exit /b 0\r\n")
	b.WriteString(")\r\n")
	b.WriteString("echo [install] %~1\r\n")
	b.WriteString("winget install --id %~1 -e --source winget --accept-package-agreements --accept-source-agreements\r\n")
	b.WriteString("if not %errorlevel% equ 0 (\r\n")
	b.WriteString("    echo [failed]  %~1\r\n")
	b.WriteString("    set /a FAILED+=1\r\n")
	b.WriteString(")\r\n")
	b.WriteString("exit /b 0\r\n")
	return b.String()
}

func uniqueWingetIDs(items []Item) []string {
	seen := map[string]bool{}
	var ids []string
	for _, it := range items {
		if it.Kind != Winget || it.ID == "" {
			continue
		}
		key := strings.ToLower(it.ID)
		if seen[key] {
			continue
		}
		seen[key] = true
		ids = append(ids, it.ID)
	}
	sort.Slice(ids, func(i, j int) bool { return strings.ToLower(ids[i]) < strings.ToLower(ids[j]) })
	return ids
}

func markdownText(res Result, opts WriteOptions) string {
	var b strings.Builder
	b.WriteString("# Manual Installation\n\n")
	fmt.Fprintf(&b, "Computer: **%s**  \n", opts.Computer)
	fmt.Fprintf(&b, "Created: %s with cfgbackup %s  \n", opts.Now.Format("2006-01-02 15:04"), opts.Version)
	fmt.Fprintf(&b, "Programs: %d · automatic via winget: %d · skipped (system): %d\n\n",
		len(res.Items), countKind(res.Items, Winget), len(res.Skipped))

	b.WriteString("## Automatic via winget\n\n")
	if n := countKind(res.Items, Winget); n > 0 {
		fmt.Fprintf(&b, "%d packages are listed in [`winget-install.cmd`](winget-install.cmd). The file checks\n", n)
		b.WriteString("whether a package is already present before installing, and counts errors.\n\n")
	} else {
		b.WriteString("No winget packages in this backup.\n\n")
	}

	if items := byKind(res.Items, Store); len(items) > 0 {
		b.WriteString("## Microsoft Store\n\n")
		b.WriteString("| Program | Version | Link |\n|---|---|---|\n")
		for _, it := range items {
			fmt.Fprintf(&b, "| %s | %s | %s |\n", mdCell(it.Name), mdCell(it.Version), mdLink("Store", it.URL))
		}
		b.WriteString("\n")
	}

	if items := byKind(res.Items, Steam); len(items) > 0 {
		b.WriteString("## Steam\n\n")
		b.WriteString("| Program | Version | Install |\n|---|---|---|\n")
		for _, it := range items {
			fmt.Fprintf(&b, "| %s | %s | %s |\n", mdCell(it.Name), mdCell(it.Version), mdLink("steam://install/"+it.ID, it.URL))
		}
		b.WriteString("\n")
	}

	if items := byKind(res.Items, Manual); len(items) > 0 {
		b.WriteString("## Manual with download link\n\n")
		b.WriteString("| Program | Version | Publisher | Download | Note |\n|---|---|---|---|---|\n")
		for _, it := range items {
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n",
				mdCell(it.Name), mdCell(it.Version), mdCell(it.Publisher), mdLink("Download", it.URL), mdCell(it.Note))
		}
		b.WriteString("\n")
	}

	if items := byKind(res.Items, Unknown); len(items) > 0 {
		b.WriteString("## No known source\n\n")
		b.WriteString("Neither winget nor the registry provides a download URL for these programs.\n")
		b.WriteString("The search leads to the manufacturer's website.\n\n")
		b.WriteString("| Program | Version | Publisher | Search |\n|---|---|---|---|\n")
		for _, it := range items {
			fmt.Fprintf(&b, "| %s | %s | %s | %s |\n",
				mdCell(it.Name), mdCell(it.Version), mdCell(it.Publisher),
				mdLink("Search", searchURL(it.Name+" download")))
		}
		b.WriteString("\n")
	}

	b.WriteString("## Notes\n\n")
	b.WriteString("- System components (Windows apps, .NET/VC++ runtimes, drivers, codecs)\n")
	b.WriteString("  are intentionally not in this list; Windows and the installers ship\n")
	b.WriteString("  them themselves. The full exclusion list is in `report.md`.\n")
	b.WriteString("- Store apps can usually be restored via the account's Store app.\n")
	b.WriteString("- Files and save games are **not** part of this backup (separate file backup).\n")
	return b.String()
}

func jsonText(res Result, opts WriteOptions) ([]byte, error) {
	counts := map[string]int{
		"total":   len(res.Items),
		"skipped": len(res.Skipped),
		"winget":  countKind(res.Items, Winget),
		"store":   countKind(res.Items, Store),
		"steam":   countKind(res.Items, Steam),
		"manual":  countKind(res.Items, Manual),
		"unknown": countKind(res.Items, Unknown),
	}
	doc := struct {
		Computer  string         `json:"computer"`
		Generated string         `json:"generated"`
		Tool      string         `json:"tool"`
		Counts    map[string]int `json:"counts"`
		Programs  []Item         `json:"programs"`
		Skipped   []Skipped      `json:"skipped"`
	}{
		Computer:  opts.Computer,
		Generated: opts.Now.Format(time.RFC3339),
		Tool:      "cfgbackup " + opts.Version,
		Counts:    counts,
		Programs:  res.Items,
		Skipped:   res.Skipped,
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

func countKind(items []Item, k Kind) int {
	n := 0
	for _, it := range items {
		if it.Kind == k {
			n++
		}
	}
	return n
}

func byKind(items []Item, k Kind) []Item {
	var out []Item
	for _, it := range items {
		if it.Kind == k {
			out = append(out, it)
		}
	}
	return out
}

func storeProductURL(id string) string {
	if id == "" {
		return ""
	}
	return "https://apps.microsoft.com/detail/" + url.PathEscape(id)
}

func storeSearchURL(name string) string {
	return "https://apps.microsoft.com/search?query=" + url.QueryEscape(name)
}

func searchURL(q string) string {
	return "https://duckduckgo.com/?q=" + url.QueryEscape(q)
}

// normalizeURL ergänzt ein fehlendes Schema; ARP speichert oft "www.firma.de".
func normalizeURL(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	lower := strings.ToLower(s)
	if strings.Contains(lower, "://") {
		return s
	}
	if !strings.Contains(s, ".") || strings.ContainsAny(s, " \t") {
		return ""
	}
	return "https://" + s
}

// mdCell macht Text tabellensicher.
func mdCell(s string) string {
	s = strings.ReplaceAll(s, "|", `\|`)
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(s)
}

func mdLink(label, target string) string {
	if target == "" {
		return "—"
	}
	target = strings.ReplaceAll(target, " ", "%20")
	label = strings.NewReplacer(`[`, `\[`, `]`, `\]`).Replace(label)
	return "[" + label + "](" + target + ")"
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
