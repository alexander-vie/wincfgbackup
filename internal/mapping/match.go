package mapping

import (
	"regexp"
	"strings"

	"cfgbackup/internal/model"
)

var (
	reBitness  = regexp.MustCompile(`\b(x64|x86|64-bit|32-bit|64bit|32bit)\b`)
	reVersion  = regexp.MustCompile(`\bv?\d+(\.\d+)+`)
	reBrackets = regexp.MustCompile(`[()\[\]]`)
	reSpaces   = regexp.MustCompile(`\s+`)
)

func compileRegex(expr string) (*regexp.Regexp, error) { return regexp.Compile(expr) }

// Lookup findet den ersten passenden Eintrag. Die Reihenfolge der Tabelle ist
// die Priorität: der speziellere Eintrag steht oben.
func (t *Table) Lookup(app model.App) *Entry {
	name := NormalizeName(app.Name)
	if name == "" {
		return nil
	}
	for i := range t.Entries {
		if t.Entries[i].matches(app, name) {
			return &t.Entries[i]
		}
	}
	return nil
}

// matches prüft einen Eintrag gegen ein Programm. Name ist Pflicht, alles
// Weitere schränkt ein.
func (e *Entry) matches(app model.App, normName string) bool {
	nameOK := false
	for _, n := range e.Match.Names {
		if NormalizeName(n) == normName {
			nameOK = true
			break
		}
	}
	if !nameOK {
		return false
	}

	if len(e.Match.Publishers) > 0 && !publisherMatches(app.Publisher, e.Match.Publishers) {
		return false
	}

	if e.Match.RegistryKey != "" {
		// Wird pro Treffer kompiliert: registry_key ist die Ausnahme (aktuell in
		// keinem Eintrag gesetzt), nicht der Normalfall.
		re, err := compileRegex(e.Match.RegistryKey)
		if err != nil || !re.MatchString(app.RegistryKey) {
			return false
		}
	}
	return true
}

// publisherMatches vergleicht Herausgeber als Teilstring in beide Richtungen:
// "NCH Software" trifft "NCH Software Pty Ltd", aber nicht "NVIDIA".
func publisherMatches(have string, want []string) bool {
	h := NormalizeName(have)
	if h == "" {
		return false
	}
	for _, w := range want {
		n := NormalizeName(w)
		if n == "" {
			continue
		}
		if strings.Contains(h, n) || strings.Contains(n, h) {
			return true
		}
	}
	return false
}
