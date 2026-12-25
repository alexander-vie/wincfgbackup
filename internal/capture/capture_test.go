package capture

import (
	"testing"

	"cfgbackup/internal/model"
)

// Die Ausgabe von `winget list` ist eine festbreite Tabelle, keine JSON- und
// keine Tab-Trennung. Dieser Test hält das Parsen an echtem Beispiel-Output fest
// (deutsche Locale), damit eine kaputte Spaltenerkennung sofort auffällt.
const wingetSample = `Name                                                                                             ID                                                                                      Version                    Verf\u00fcgbar Quelle
-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------
7-Zip 26.06 (x64)                                                                                7zip.7zip                                                                               26.06                                winget
ABBYY FineReader 14                                                                              ARP\Machine\X64\{F14000FE-0001-6400-0000-074957833700}                                  14.7.272
Adobe Acrobat (64-bit)                                                                           Adobe.Acrobat.Reader.64-bit                                                             26.003.22110                         winget
Alpha Polaris : A Horror Adventure Game                                                          ARP\Machine\X64\Steam App 405780                                                        Unknown
Bulk Rename Utility 4.1.0.1 (64-bit)                                                             TGRMNSoftware.BulkRenameUtility                                                         4.1.0.1                              winget
PDF24 Creator 11.35.0                                                                            XPFD51H3VQZFM0                                                                          11.35.0                                        msstore
`

func TestParseWingetListMSStore(t *testing.T) {
	apps := parseWingetList(wingetSample)
	if len(apps) != 6 {
		t.Fatalf("%d Zeilen geparst, erwartet 6", len(apps))
	}
	ms := apps[5]
	if ms.Name != "PDF24 Creator 11.35.0" {
		t.Errorf("Name = %q", ms.Name)
	}
	if ms.WingetID != "XPFD51H3VQZFM0" {
		t.Errorf("WingetID = %q", ms.WingetID)
	}
	if ms.WingetSource != "msstore" {
		t.Errorf("WingetSource = %q, erwartet msstore", ms.WingetSource)
	}
	if ms.Version != "11.35.0" {
		t.Errorf("Version = %q", ms.Version)
	}
}

func TestParseWingetList(t *testing.T) {
	apps := parseWingetList(wingetSample)
	if len(apps) != 6 {
		t.Fatalf("%d Zeilen geparst, erwartet 6", len(apps))
	}

	// Erste Zeile: echte winget-ID mit Version und Quelle.
	if apps[0].Name != "7-Zip 26.06 (x64)" {
		t.Errorf("Name[0] = %q", apps[0].Name)
	}
	if apps[0].WingetID != "7zip.7zip" {
		t.Errorf("WingetID[0] = %q", apps[0].WingetID)
	}
	if apps[0].Version != "26.06" {
		t.Errorf("Version[0] = %q", apps[0].Version)
	}

	// Zweite Zeile: ARP-ID mit Leerzeichen-freiem Schlüssel, Version folgt.
	if apps[1].WingetID != `ARP\Machine\X64\{F14000FE-0001-6400-0000-074957833700}` {
		t.Errorf("WingetID[1] = %q", apps[1].WingetID)
	}
	if apps[1].Version != "14.7.272" {
		t.Errorf("Version[1] = %q", apps[1].Version)
	}

	// Steam-ID enthält ein Leerzeichen und muss zusammenbleiben.
	if apps[3].WingetID != `ARP\Machine\X64\Steam App 405780` {
		t.Errorf("Steam-ID = %q", apps[3].WingetID)
	}
	if apps[3].Version != "Unknown" {
		t.Errorf("Steam-Version = %q", apps[3].Version)
	}
}

// Without the dash separator the parser must not treat header/separator lines as
// data.
func TestParseWingetListSkipsHeader(t *testing.T) {
	apps := parseWingetList(wingetSample)
	for _, a := range apps {
		if a.Name == "Name" || a.Name == "" {
			t.Fatalf("Kopfzeile als Daten geparst: %+v", a)
		}
	}
}

// Merge muss dieselbe Installation aus ARP und winget zu einem Eintrag machen und
// dabei die winget-ID übernehmen, aber Namen/Publisher aus ARP behalten.
func TestMergeARpAndWinget(t *testing.T) {
	arp := []model.App{
		{Name: "7-Zip 26.06 (x64)", Version: "26.06", Publisher: "Igor Pavlov",
			WingetID: `ARP\HKLM64\7-Zip`, RegistryKey: `HKLM64\SA\7-Zip`},
	}
	wg := []model.App{
		{Name: "7-Zip 26.06 (x64)", Version: "26.06", WingetID: "7zip.7zip"},
	}

	merged := merge(arp, wg)
	if len(merged) != 1 {
		t.Fatalf("%d Einträge nach Merge, erwartet 1", len(merged))
	}
	got := merged[0]
	if got.WingetID != "7zip.7zip" {
		t.Errorf("WingetID = %q, erwartet 7zip.7zip (aus winget-Zeile)", got.WingetID)
	}
	if got.Publisher != "Igor Pavlov" {
		t.Errorf("Publisher = %q, erwartet aus ARP erhalten", got.Publisher)
	}
	if got.RegistryKey == "" {
		t.Error("RegistryKey verloren — ARP-Felder müssen erhalten bleiben")
	}
}

// Ein Programm nur aus der Registry (kein winget-Treffer) behält seine ARP-ID,
// damit HasWingetID() es korrekt als "nicht automatisch installierbar" wertet.
func TestMergeARPOnlyKeepsARPID(t *testing.T) {
	arp := []model.App{
		{Name: "Altes Spiel", Version: "1.0", WingetID: `ARP\HKLM64\Altes Spiel`},
	}
	merged := merge(arp, nil)
	if len(merged) != 1 {
		t.Fatalf("%d Einträge, erwartet 1", len(merged))
	}
	if merged[0].HasWingetID() {
		t.Error("ARP-only-Eintrag darf keine echte winget-ID melden")
	}
}

// Zwei verschiedene Hauptversionen dürfen NICHT zusammengeführt werden.
func TestMergeKeepsDifferentMajorVersions(t *testing.T) {
	arp := []model.App{
		{Name: "Python 3.10", Version: "3.10.11", WingetID: `ARP\HKLM64\py310`},
		{Name: "Python 3.10", Version: "3.12.4", WingetID: `ARP\HKLM64\py312`},
	}
	merged := merge(arp, nil)
	if len(merged) != 2 {
		t.Fatalf("%d Einträge, erwartet 2 (verschiedene Hauptversionen)", len(merged))
	}
}

func TestArchOf(t *testing.T) {
	cases := []struct{ name, want string }{
		{"7-Zip 26.06 (x64)", "64"},
		{"Acrobat (64-bit)", "64"},
		{"Altes Tool (x86)", "32"},
		{"Tool ohne Angabe", ""},
	}
	for _, c := range cases {
		if got := archOf(c.name); got != c.want {
			t.Errorf("archOf(%q) = %q, erwartet %q", c.name, got, c.want)
		}
	}
}

func TestVersionKey(t *testing.T) {
	cases := []struct{ in, want string }{
		{"11.33.0", "11.33"},
		{"v10.0.1", "10.0"},
		{"Unknown", "unknown"},
		{"", "unknown"},
		{"2026.2608.1.0", "2026.2608"},
	}
	for _, c := range cases {
		if got := versionKey(c.in); got != c.want {
			t.Errorf("versionKey(%q) = %q, erwartet %q", c.in, got, c.want)
		}
	}
}

func TestLooksLikeWingetID(t *testing.T) {
	cases := []struct {
		id   string
		want bool
	}{
		{"7zip.7zip", true},
		{"Microsoft.VisualStudioCode", true},
		{`ARP\Machine\X64\foo`, false},
		{`MSIX\AdobeAcrobatReader_1.0_x64`, false},
		{"Steam App 405780", false},
		{"ohne punkt", false},
	}
	for _, c := range cases {
		if got := looksLikeWingetID(c.id); got != c.want {
			t.Errorf("looksLikeWingetID(%q) = %v, erwartet %v", c.id, got, c.want)
		}
	}
}
