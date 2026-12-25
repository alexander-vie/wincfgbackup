package mapping

import (
	"sort"
	"testing"

	"cfgbackup/internal/model"
)

// Die eingebettete Tabelle ist kein Beispiel, sondern Betriebsmittel. Wenn sie
// nicht validiert, darf das Binary nicht gebaut werden — deshalb dieser Test
// statt einer Prüfung zur Laufzeit.
func TestEmbeddedTableIsValid(t *testing.T) {
	tab, err := Load()
	if err != nil {
		t.Fatalf("Tabelle laden: %v", err)
	}
	if errs := tab.Validate(); len(errs) > 0 {
		for _, e := range errs {
			t.Errorf("Tabelle: %v", e)
		}
		t.Fatal("eingebettete Tabelle ist ungültig")
	}
	if tab.Schema != Schema {
		t.Errorf("Schema = %q, erwartet %q", tab.Schema, Schema)
	}
}

// Diese Zahlen sind der Stand vom 2026-11-19. Sie stehen hier, damit eine
// versehentlich gelöschte oder umklassifizierte Zeile auffällt: die
// Programmlisten hängen an jeder einzelnen Entscheidung.
func TestEmbeddedTableCounts(t *testing.T) {
	tab, err := Load()
	if err != nil {
		t.Fatalf("Tabelle laden: %v", err)
	}

	byType := map[model.SourceType]int{}
	verified := 0
	for _, e := range tab.Entries {
		byType[e.Source.Type]++
		if e.Verified != nil {
			verified++
		}
	}

	want := map[model.SourceType]int{
		model.SourceWinget:  12,
		model.SourceMSStore: 1,
		model.SourceURL:     11,
		model.SourceManual:  31,
		model.SourceSkip:    28,
	}
	var types []string
	for typ := range byType {
		types = append(types, string(typ))
	}
	sort.Strings(types)
	for _, typ := range types {
		if got, ok := want[model.SourceType(typ)]; !ok || got != byType[model.SourceType(typ)] {
			t.Errorf("%s: %d Einträge, erwartet %d", typ, byType[model.SourceType(typ)], want[model.SourceType(typ)])
		}
	}
	for typ, n := range want {
		if byType[typ] != n {
			t.Errorf("%s: %d Einträge, erwartet %d", typ, byType[typ], n)
		}
	}
	if len(tab.Entries) != 83 {
		t.Errorf("%d Einträge, erwartet 83", len(tab.Entries))
	}
	// 12 winget + 1 msstore + 1 url (opencode, dort belegt die Prüfung die
	// falsche winget-Zuordnung).
	if verified != 14 {
		t.Errorf("%d geprüfte Einträge, erwartet 14", verified)
	}
}

// Nur Einträge mit `verified` gelten als sicher automatisch. Bei winget und
// msstore ist das keine Formalie: eine ungeprüfte ID ist genau die Sorte
// Fehler, die das falsche Produkt installiert.
func TestFetchSourcesAreVerified(t *testing.T) {
	tab, err := Load()
	if err != nil {
		t.Fatalf("Tabelle laden: %v", err)
	}
	for _, e := range tab.Entries {
		switch e.Source.Type {
		case model.SourceWinget, model.SourceMSStore:
			if e.Verified == nil {
				t.Errorf("%s (%s): %s-Eintrag ohne verified-Block", e.ID, e.Source.Target(), e.Source.Type)
			}
		case model.SourceManual, model.SourceSkip:
			if e.Source.Note == "" {
				t.Errorf("%s: %s ohne Begründung", e.ID, e.Source.Type)
			}
		}
	}
}

func TestLookupPrefersTableOverWinget(t *testing.T) {
	tab, err := Load()
	if err != nil {
		t.Fatalf("Tabelle laden: %v", err)
	}
	// opencode ist der belegte Fall: winget liefert eine ID, die auf ein fremdes
	// Produkt zeigt. Der Tabelleneintrag muss trotzdem gewinnen.
	app := model.App{
		Name:      "opencode",
		Publisher: "SST",
		WingetID:  "Anomaly.OpenCode.Desktop",
	}
	e := tab.Lookup(app)
	if e == nil {
		t.Fatal("opencode wurde nicht gemappt")
	}
	if e.ID != "map:opencode" {
		t.Fatalf("opencode wurde auf %q gemappt", e.ID)
	}
	if e.Source.Type != model.SourceURL {
		t.Errorf("Quelle = %q, erwartet url (kein stilles Setup eines fremden Produkts)", e.Source.Type)
	}
}

func TestLookupRespectsPublisher(t *testing.T) {
	tab := &Table{Schema: Schema, Entries: []Entry{{
		ID:    "map:test",
		Match: Match{Names: []string{"Tool 1.0"}, Publishers: []string{"NCH Software"}},
		Source: model.Source{
			Type: model.SourceURL, URL: "https://example.invalid",
		},
	}}}

	if got := tab.Lookup(model.App{Name: "Tool", Publisher: "NCH Software Pty Ltd"}); got == nil {
		t.Error("Herausgeber sollte als Teilstring treffen")
	}
	if got := tab.Lookup(model.App{Name: "Tool", Publisher: "NVIDIA Corporation"}); got != nil {
		t.Error("fremder Herausgeber darf nicht treffen")
	}
}

func TestLookupByRegistryKey(t *testing.T) {
	tab := &Table{Schema: Schema, Entries: []Entry{{
		ID:    "map:dup",
		Match: Match{Names: []string{"JDownloader 2"}, RegistryKey: `NoMeta$`},
		Source: model.Source{
			Type: model.SourceSkip, Note: "doppelte ARP-Zeile",
		},
	}}}

	if got := tab.Lookup(model.App{Name: "JDownloader 2", RegistryKey: `HKLM64\...\JDownloader 2NoMeta`}); got == nil {
		t.Error("registry_key sollte treffen")
	}
	if got := tab.Lookup(model.App{Name: "JDownloader 2", RegistryKey: `HKLM64\...\JDownloader 2`}); got != nil {
		t.Error("registry_key darf nicht auf die andere Zeile passen")
	}
}

func TestNormalizeName(t *testing.T) {
	cases := []struct{ in, want string }{
		{"PDF24 Creator 11.33.0", "pdf24 creator"},
		{"7-Zip 26.00 (x64)", "7-zip"},
		{"Notepad++ (64-bit)", "notepad++"},
		{"Microsoft® Windows™ SDK 10.0.22621", "microsoft windows sdk"},
		{"  Doppel   Leerzeichen  ", "doppel leerzeichen"},
		{"", ""},
	}
	for _, c := range cases {
		if got := NormalizeName(c.in); got != c.want {
			t.Errorf("NormalizeName(%q) = %q, erwartet %q", c.in, got, c.want)
		}
	}
}

// Ein Tippfehler in der YAML soll laut scheitern, nicht still ignoriert werden.
func TestParseRejectsUnknownFields(t *testing.T) {
	_, err := Parse([]byte(`
schema: migration-mapping/v1
entries:
  - id: map:x
    match:
      names: ["X"]
    source:
      type: skip
      note: "Test"
    unbekannt: true
`))
	if err == nil {
		t.Fatal("unbekanntes Feld wurde akzeptiert")
	}
}

func TestParseRejectsSecondDocument(t *testing.T) {
	_, err := Parse([]byte(`
schema: migration-mapping/v1
entries:
  - id: map:x
    match:
      names: ["X"]
    source:
      type: skip
      note: "Test"
---
schema: migration-mapping/v1
entries: []
`))
	if err == nil {
		t.Fatal("zweites YAML-Dokument wurde akzeptiert")
	}
}
