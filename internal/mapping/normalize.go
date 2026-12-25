package mapping

import (
	"strings"
	"unicode"
)

// NormalizeName bringt Anzeigenamen auf eine vergleichbare Form. Dieselbe
// Normalisierung läuft auf beiden Seiten — Tabelle und Inventar —, damit
// "PDF24 Creator 11.33.0" und "PDF24 Creator" dasselbe sind.
//
// Die Regel entspricht der Prüflogik des früheren Migrationswerkzeugs:
// Kleinschreibung, Markenzeichen weg, Bitness weg, Versionsnummern weg,
// Klammern zu Leerzeichen, Mehrfach-Leerzeichen zusammen, Rand-Trenner weg.
//
// Was hier nicht passiert: Stemming, Tippfehler-Toleranz, Übersetzung. Ein
// ähnlicher Name ist kein Treffer — dafür gibt es `winget_id`, `registry_key`
// und die Prüfung von Hand.
func NormalizeName(s string) string {
	s = strings.ToLower(s)

	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch r {
		case '®', '™', '©', '…':
			continue
		}
		b.WriteRune(r)
	}
	s = b.String()

	s = reBitness.ReplaceAllString(s, "")
	s = reVersion.ReplaceAllString(s, " ")
	s = reBrackets.ReplaceAllString(s, " ")
	s = reSpaces.ReplaceAllString(s, " ")
	return strings.TrimFunc(s, func(r rune) bool {
		return r == ' ' || r == '-' || r == ',' || r == '.' || unicode.IsSpace(r)
	})
}
