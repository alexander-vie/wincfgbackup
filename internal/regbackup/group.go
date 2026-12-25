package regbackup

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"cfgbackup/internal/mapping"
	"cfgbackup/internal/model"
)

// systemVendors sind Zweige unter HKCU\Software, die Windows selbst verwaltet
// und die kein Programm-Backup sind. Microsoft bündelt darin Windows, Office,
// Defender und Store-Konfiguration; ein Import wäre hier riskant und wertlos.
var systemVendors = map[string]bool{
	"classes":                true,
	"microsoft":              true,
	"policies":               true,
	"registeredapplications": true,
	"clients":                true,
	"im providers":           true,
	"odbc":                   true,
	"wow6432node":            true,
}

// IsSystemVendor meldet, ob ein Top-Level-Zweig unter HKCU\Software
// grundsätzlich nicht exportiert wird.
func IsSystemVendor(name string) bool {
	return systemVendors[strings.ToLower(strings.TrimSpace(name))]
}

var reGUID = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// IsGUIDName erkennt Installer-/Paket-GUIDs als Zweignamen.
func IsGUIDName(name string) bool { return reGUID.MatchString(strings.TrimSpace(name)) }

// stopwords sind zu allgemeine Tokens für einen Namensvergleich.
var stopwords = map[string]bool{
	"inc": true, "llc": true, "ltd": true, "gmbh": true, "corp": true,
	"the": true, "and": true, "und": true, "software": true, "corporation": true,
	"limited": true, "co": true, "kg": true, "ag": true, "team": true,
}

// tokens zerlegt einen Namen in aussagekräftige Kleinschreibungs-Tokens.
func tokens(s string) []string {
	seen := map[string]bool{}
	var out []string
	for _, tok := range strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		t := strings.ToLower(tok)
		if len(t) < 3 || stopwords[t] || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	return out
}

// MatchApps liefert die installierten Programme, die plausibel zu einem
// Herstellerzweig gehören. Die Zuordnung ist nur eine Anzeigehilfe für den
// Index — exportiert wird der Zweig unabhängig davon.
func MatchApps(vendor string, apps []model.App) []string {
	vnorm := mapping.NormalizeName(vendor)
	vt := tokens(vendor)
	if vnorm == "" && len(vt) == 0 {
		return nil
	}

	seen := map[string]bool{}
	var out []string
	for _, a := range apps {
		anorm := mapping.NormalizeName(a.Name)
		hit := false
		if vnorm != "" && anorm != "" {
			// "7-Zip" ↔ "7-Zip 26.06 (x64)", "Adobe" ↔ "Adobe Acrobat Reader"
			if anorm == vnorm || strings.Contains(anorm, vnorm) {
				hit = true
			}
		}
		if !hit {
			// Nur exakte Tokens: "games" darf nicht "Game Bar" treffen, sonst
			// zeigt der Index falsche Programme an.
			for _, at := range append(tokens(a.Name), tokens(a.Publisher)...) {
				for _, v := range vt {
					if at == v {
						hit = true
						break
					}
				}
				if hit {
					break
				}
			}
		}
		if hit && !seen[a.Name] {
			seen[a.Name] = true
			out = append(out, a.Name)
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i]) < strings.ToLower(out[j]) })
	return out
}

// reservedNames sind unter Windows nicht als Dateiname erlaubt.
var reservedNames = map[string]bool{
	"con": true, "prn": true, "aux": true, "nul": true,
	"com1": true, "com2": true, "com3": true, "com4": true, "com5": true,
	"com6": true, "com7": true, "com8": true, "com9": true,
	"lpt1": true, "lpt2": true, "lpt3": true, "lpt4": true, "lpt5": true,
	"lpt6": true, "lpt7": true, "lpt8": true, "lpt9": true,
}

// SafeFileName macht aus einem Zweignamen einen Dateinamen ohne Pfadtrenner und
// ohne unter Windows verbotene Zeichen.
func SafeFileName(name string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(name) {
		switch r {
		case '<', '>', ':', '"', '/', '\\', '|', '?', '*':
			b.WriteRune('_')
		default:
			if r < 0x20 {
				b.WriteRune('_')
				continue
			}
			b.WriteRune(r)
		}
	}
	s := strings.Trim(b.String(), " .")
	if s == "" {
		s = "unnamed"
	}
	// Windows begrenzt Namen auf 255 Zeichen; 100 genügen und lassen Platz für
	// ein Suffix bei Kollisionen.
	if rs := []rune(s); len(rs) > 100 {
		s = strings.Trim(string(rs[:100]), " .")
	}
	if reservedNames[strings.ToLower(s)] {
		s = "_" + s
	}
	return s
}

// FileNames vergibt eindeutige Dateinamen (ohne Endung) für eine Liste von
// Gruppennamen. Kollisionen werden mit -2, -3 … aufgelöst; Groß-/Kleinschreibung
// zählt dabei als gleich, weil Windows-Dateisysteme das meist auch tun.
func FileNames(names []string) map[string]string {
	used := map[string]bool{}
	out := make(map[string]string, len(names))
	for _, n := range names {
		base := SafeFileName(n)
		candidate := base
		for i := 2; used[strings.ToLower(candidate)]; i++ {
			candidate = base + "-" + strconv.Itoa(i)
		}
		used[strings.ToLower(candidate)] = true
		out[n] = candidate
	}
	return out
}
