// Package mapping ist die kuratierte Zuordnung von installierter Software zu
// einer Installationsquelle.
//
// Die Tabelle liegt als software.yaml neben diesem Paket und wird eingebettet —
// ein Binary ohne Tabelle wäre nutzlos, und eine Tabelle, die zur Laufzeit
// fehlen kann, ist ein Betriebsrisiko.
//
// Sie ist Override und Fallback zugleich: Ein Treffer hier gewinnt gegen die
// automatische winget-Zuordnung, auch wenn winget eine ID geliefert hat
// (Beleg: "opencode" → Anomaly.OpenCode.Desktop, ein fremdes Produkt).
package mapping

import (
	"bytes"
	_ "embed"
	"fmt"
	"io"
	"os"
	"strings"

	"gopkg.in/yaml.v3"

	"cfgbackup/internal/model"
)

// Schema ist die Version des Tabellenformats.
const Schema = "migration-mapping/v1"

//go:embed software.yaml
var embedded []byte

// Table ist die gesamte Tabelle.
type Table struct {
	Schema  string  `yaml:"schema" json:"schema"`
	Updated string  `yaml:"updated" json:"updated"`
	Entries []Entry `yaml:"entries" json:"entries"`
}

// Entry ist eine Zeile der Tabelle.
type Entry struct {
	ID       string        `yaml:"id" json:"id"`
	Group    string        `yaml:"group,omitempty" json:"group,omitempty"` // z. B. "spiel"
	Match    Match         `yaml:"match" json:"match"`
	Source   model.Source  `yaml:"source" json:"source"`
	Verified *Verification `yaml:"verified,omitempty" json:"verified,omitempty"`
}

// Match beschreibt, woran ein installiertes Programm erkannt wird.
type Match struct {
	Names       []string `yaml:"names" json:"names"`
	Publishers  []string `yaml:"publishers,omitempty" json:"publishers,omitempty"`
	RegistryKey string   `yaml:"registry_key,omitempty" json:"registryKey,omitempty"` // Regex
	WingetID    string   `yaml:"winget_id,omitempty" json:"wingetId,omitempty"`       // dokumentiert eine Korrektur
}

// Verification belegt, dass ein Eintrag von Hand geprüft wurde. Nur solche
// Einträge gelten als "sicher automatisch"; alles andere ist ein Vorschlag.
type Verification struct {
	At             string `yaml:"at" json:"at"`
	How            string `yaml:"how" json:"how"`
	PackageVersion string `yaml:"package_version,omitempty" json:"packageVersion,omitempty"`
}

// Load liest die eingebettete Tabelle.
func Load() (*Table, error) { return Parse(embedded) }

// LoadFile liest eine Tabelle von der Platte — für die Arbeit am Bestand, damit
// man nicht für jede Änderung neu bauen muss.
func LoadFile(path string) (*Table, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(b)
}

// Parse liest eine Tabelle und weist unbekannte YAML-Felder zurück. Ein Tippfehler
// in der Tabelle soll laut scheitern, nicht still ignoriert werden.
func Parse(data []byte) (*Table, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)

	var t Table
	if err := dec.Decode(&t); err != nil {
		return nil, fmt.Errorf("read table: %w", err)
	}
	// Eine zweite Dokument-Ebene wäre ein Zeichen für kaputte Formatierung.
	var extra any
	if err := dec.Decode(&extra); err != nil && err != io.EOF {
		return nil, fmt.Errorf("read table: %w", err)
	} else if err == nil {
		return nil, fmt.Errorf("table contains more than one YAML document")
	}
	return &t, nil
}

// Validate prüft die Tabelle vollständig und sammelt alle Fehler, statt beim
// ersten abzubrechen. Wer die Tabelle pflegt, will die ganze Liste sehen.
func (t *Table) Validate() []error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	if t.Schema != Schema {
		add("schema is %q, expected %q", t.Schema, Schema)
	}
	if len(t.Entries) == 0 {
		add("table contains no entries")
		return errs
	}

	seen := make(map[string]bool, len(t.Entries))
	for i, e := range t.Entries {
		where := e.ID
		if where == "" {
			where = fmt.Sprintf("entries[%d]", i)
			add("%s: id missing", where)
		} else if !strings.HasPrefix(e.ID, "map:") {
			add("%s: id must start with \"map:\"", where)
		}
		if seen[e.ID] {
			add("%s: duplicate id", where)
		}
		seen[e.ID] = true

		if len(e.Match.Names) == 0 {
			add("%s: match.names missing or empty", where)
		}
		for _, n := range e.Match.Names {
			if strings.TrimSpace(n) == "" {
				add("%s: match.names contains an empty name", where)
			}
		}
		if e.Match.RegistryKey != "" {
			if _, err := compileRegex(e.Match.RegistryKey); err != nil {
				add("%s: match.registry_key is not a valid expression: %v", where, err)
			}
		}
		if err := e.Source.Valid(); err != nil {
			add("%s: %v", where, err)
		}
	}
	return errs
}
