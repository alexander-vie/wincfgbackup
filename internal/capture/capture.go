// Package capture erfasst, welche Programme auf einem Windows-Rechner installiert
// sind. Es ist die einzige Stelle, die von der laufenden Maschine liest; alles
// danach arbeitet gegen das erfasste Inventar.
//
// Zwei Quellen, die sich ergänzen:
//
//   - Registry-ARP (HKLM64, HKLM32, HKCU): liefert Name, Version, Publisher,
//     InstallLocation und Produktseite für alles, was einen Uninstall-Eintrag
//     hat — auch Spiele und portable Tools, die winget nicht kennt.
//   - `winget list`: liefert die installierbare winget-ID. Ohne sie lässt sich
//     ein Programm nicht automatisch wiederherstellen.
//
// Beide werden vor der Weiterverarbeitung zusammengeführt (Merge), sonst steht
// dieselbe Installation zweimal im Inventar.
package capture

import (
	"bytes"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"cfgbackup/internal/mapping"
	"cfgbackup/internal/model"
)

// CaptureApps liefert die installierten Programme dieses Rechners, aus Registry
// und winget zusammengeführt. Nicht verfügbare Quellen werden als Warnung
// gemeldet, solange die andere Quelle noch liefert. Auf Systemen ohne Registry
// (kein Windows) ist die Liste leer und der Fehler erklärt warum.
func CaptureApps() ([]model.App, []string, error) {
	arp, arpErr := readARP()
	wg, wgErr := readWinget()

	var warnings []string
	if arpErr != nil {
		warnings = append(warnings, "registry inventory not readable: "+arpErr.Error())
	}
	if wgErr != nil {
		warnings = append(warnings, "winget list not readable: "+wgErr.Error())
	}

	if arpErr != nil && wgErr != nil {
		// Beide Quellen ausgefallen: das ist ein echter Fehler, kein leeres Ergebnis.
		return nil, warnings, arpErr
	}

	merged := merge(arp, wg)
	sort.Slice(merged, func(i, j int) bool {
		return strings.ToLower(merged[i].Name) < strings.ToLower(merged[j].Name)
	})
	return merged, warnings, nil
}

// entry ist eine Quelle vor dem Zusammenführen: ein ARP- oder winget-Eintrag mit
// den Schlüsseln, nach denen gleiche Installationen erkannt werden.
type entry struct {
	app  model.App
	kind string // "arp" oder "winget"
	norm string
	arch string
	vkey string
}

func newEntry(app model.App, kind string) entry {
	return entry{
		app:  app,
		kind: kind,
		norm: mapping.NormalizeName(app.Name),
		arch: archOf(app.Name),
		vkey: versionKey(app.Version),
	}
}

// merge fasst ARP- und winget-Einträge derselben Installation zusammen. Gewinner
// der Felder ist der ARP-Eintrag (er hat Publisher und InstallLocation); die
// winget-ID kommt von der winget-Zeile, falls vorhanden.
func merge(arp, wg []model.App) []model.App {
	groups := map[string][]entry{}
	order := []string{}

	add := func(app model.App, kind string) {
		e := newEntry(app, kind)
		key := e.norm + "|" + e.vkey + "|" + e.arch
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], e)
	}
	for _, a := range arp {
		add(a, "arp")
	}
	for _, a := range wg {
		add(a, "winget")
	}

	out := make([]model.App, 0, len(order))
	for _, key := range order {
		g := groups[key]
		var base *entry
		var wingetID, wingetSource string
		for i := range g {
			if g[i].kind == "arp" && base == nil {
				base = &g[i]
			}
			if g[i].kind == "winget" && g[i].app.HasWingetID() && wingetID == "" {
				wingetID = g[i].app.WingetID
				wingetSource = g[i].app.WingetSource
			}
		}
		if base == nil {
			base = &g[0]
		}
		app := base.app
		if wingetID != "" {
			app.WingetID = wingetID
			app.WingetSource = wingetSource
		}
		out = append(out, app)
	}
	return out
}

// readWinget ruft `winget list` auf und parst die festbreite Tabelle. Fehlt
// winget, ist das kein harter Fehler — die Registry liefert trotzdem ein Inventar.
func readWinget() ([]model.App, error) {
	cmd := exec.Command("winget", "list", "--accept-source-agreements", "--disable-interactivity")
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	return parseWingetList(out.String()), nil
}

// Die winget-Tabelle trennt Spalten mit mindestens zwei Leerzeichen; einzelne
// Leerzeichen gehören zum Namen oder zur ID (z. B. "Steam App 405780").
var reColSep = regexp.MustCompile(`\s{2,}`)

// parseWingetList liest die festbreite Ausgabe von `winget list`. Aufbau:
//
//	Name                     ID                    Version   Verfügbar  Quelle
//	--------------------------------------------------------------
//	7-Zip 26.06 (x64)       7zip.7zip             26.06                winget
//
// Die Quelle-Spalte (winget/msstore) fällt weg, die Verfügbar-Spalte ist optional.
func parseWingetList(raw string) []model.App {
	var apps []model.App
	seenData := false

	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		if !seenData {
			// Der Datenteil beginnt nach der Trennlinie aus vielen '-'.
			if isSeparator(line) {
				seenData = true
			}
			continue
		}

		cols := reColSep.Split(strings.TrimRight(line, " "), -1)
		// Erste Spalte ist der Name (kann selbst Mehrfach-Leerzeichen haben, dann
		// ist die Aufteilung zu grob — solche Zeilen überspringen wir lieber, als
		// zu raten).
		if len(cols) < 2 {
			continue
		}
		name := strings.TrimSpace(cols[0])
		if name == "" {
			continue
		}

		// Quelle steht als letzte Spalte, wenn winget sie ausgibt.
		source := ""
		if len(cols) >= 3 {
			if last := strings.TrimSpace(cols[len(cols)-1]); last == "winget" || last == "msstore" {
				source = last
				cols = cols[:len(cols)-1]
			}
		}

		// ID suchen: eine winget-Paket-ID (Hersteller.Produkt), ein ARP-/MSIX-/
		// Steam-Eintrag oder eine Store-Produkt-ID (source=msstore).
		id := strings.TrimSpace(cols[1])
		valid := looksLikeWingetID(id) || looksLikeARPID(id)
		if source == "msstore" && id != "" && !strings.ContainsAny(id, " \t") {
			valid = true
		}
		if !valid {
			continue
		}

		// Version ist die nächste Spalte (kann "Unknown" sein).
		version := ""
		if len(cols) >= 3 {
			version = strings.TrimSpace(cols[2])
		}

		apps = append(apps, model.App{
			Name:         name,
			Version:      version,
			WingetID:     id,
			WingetSource: source,
		})
	}
	return apps
}

func isSeparator(line string) bool {
	t := strings.TrimSpace(line)
	if len(t) < 10 {
		return false
	}
	for _, r := range t {
		if r != '-' {
			return false
		}
	}
	return true
}

var reWingetID = regexp.MustCompile(`^[A-Za-z0-9][\w.+-]*\.[\w.+-]+$`)

// looksLikeWingetID erkennt "Hersteller.Produkt". ARP-/MSIX-Präfixe sind keine
// echten winget-IDs und werden separat behandelt.
func looksLikeWingetID(s string) bool {
	if looksLikeARPID(s) {
		return false
	}
	return reWingetID.MatchString(s) && strings.ContainsAny(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ")
}

// looksLikeARPID erkennt "ARP\...", "MSIX\..." und "Steam App ...".
func looksLikeARPID(s string) bool {
	u := strings.ToUpper(s)
	return strings.HasPrefix(u, "ARP\\") ||
		strings.HasPrefix(u, "MSIX\\") ||
		strings.HasPrefix(s, "Steam App ")
}

var (
	reArch64 = regexp.MustCompile(`(?i)(x64|64-bit|64bit|64 bits)`)
	reArch32 = regexp.MustCompile(`(?i)(x86|32-bit|32bit|32 bits)`)
)

// archOf liest die Bitness aus dem Anzeigenamen, weil die Normalisierung sie
// bewusst entfernt (x64 und x86 wären sonst derselbe Name).
func archOf(name string) string {
	if reArch64.MatchString(name) {
		return "64"
	}
	if reArch32.MatchString(name) {
		return "32"
	}
	return ""
}

// versionKey reduziert eine Version auf Haupt- und Nebenversion; nur so gelten
// "11.33.0" und "11.33.5" als dieselbe Produktlinie beim Zusammenführen.
func versionKey(v string) string {
	main := mainVersion(v)
	if main == "" {
		return "unknown"
	}
	return main
}

var reVersionNum = regexp.MustCompile(`\d+(\.\d+)*`)

func mainVersion(v string) string {
	m := reVersionNum.FindString(v)
	if m == "" {
		return ""
	}
	parts := strings.Split(m, ".")
	if len(parts) == 1 {
		return parts[0]
	}
	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return ""
	}
	return strconv.Itoa(major) + "." + strconv.Itoa(minor)
}
