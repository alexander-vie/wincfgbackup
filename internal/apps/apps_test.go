package apps

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cfgbackup/internal/mapping"
	"cfgbackup/internal/model"
)

func testTable() *mapping.Table {
	return &mapping.Table{Entries: []mapping.Entry{
		{
			ID:    "map:opencode",
			Match: mapping.Match{Names: []string{"opencode"}},
			Source: model.Source{
				Type: model.SourceURL,
				URL:  "https://opencode.ai",
			},
			Verified: &mapping.Verification{At: "2026-01-01", How: "Test"},
		},
		{
			ID:     "map:altes-tool",
			Match:  mapping.Match{Names: []string{"Altes Tool"}},
			Source: model.Source{Type: model.SourceManual, Note: "Kaufsoftware, Key nötig"},
		},
		{
			ID:     "map:treiber",
			Match:  mapping.Match{Names: []string{"Treiber Ding"}},
			Source: model.Source{Type: model.SourceSkip, Note: "Treiber"},
		},
	}}
}

func TestBuildKinds(t *testing.T) {
	installed := []model.App{
		{Name: "7-Zip 26.06 (x64)", Version: "26.06", WingetID: "7zip.7zip"},
		{Name: "PDF24 Creator 11.35.0", Version: "11.35.0", WingetID: "XPFD51H3VQZFM0", WingetSource: "msstore"},
		{Name: "Detroit: Become Human", Version: "Unknown",
			RegistryKey: `HKLM64\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\Steam App 1222140`,
			WingetID:    `ARP\Machine\X64\Steam App 1222140`},
		{Name: "Kleines Tool", WingetID: `ARP\HKCU\x`, URL: "www.example.com"},
		{Name: "Microsoft .NET Runtime - 8.0.34 (x64)"},
		{Name: "opencode", WingetID: "Anomaly.OpenCode.Desktop"},
		{Name: "Altes Tool", WingetID: `ARP\HKLM64\alt`},
		{Name: "Treiber Ding", WingetID: "Foo.Driver"},
		{Name: "MSIX Ding", WingetID: `MSIX\WhatsApp_2.1_x64__abc`},
		{Name: "Rätselhaft"},
	}

	res := Build(installed, testTable())
	byName := map[string]Item{}
	for _, it := range res.Items {
		byName[it.Name] = it
	}
	if len(res.Skipped) != 2 {
		t.Errorf("%d ausgelassen, erwartet 2: %+v", len(res.Skipped), res.Skipped)
	}

	cases := []struct {
		name string
		kind Kind
		id   string
		url  string
	}{
		{"7-Zip 26.06 (x64)", Winget, "7zip.7zip", ""},
		{"PDF24 Creator 11.35.0", Store, "XPFD51H3VQZFM0", "https://apps.microsoft.com/detail/XPFD51H3VQZFM0"},
		{"Detroit: Become Human", Steam, "1222140", "steam://install/1222140"},
		{"Kleines Tool", Manual, "", "https://www.example.com"},
		{"opencode", Manual, "", "https://opencode.ai"},
		{"Altes Tool", Manual, "", ""},
		{"MSIX Ding", Store, "WhatsApp_2.1_x64__abc", ""},
		{"Rätselhaft", Unknown, "", ""},
	}
	for _, c := range cases {
		it, ok := byName[c.name]
		if !ok {
			t.Errorf("%q fehlt im Ergebnis", c.name)
			continue
		}
		if it.Kind != c.kind {
			t.Errorf("%q: Kind = %q, erwartet %q", c.name, it.Kind, c.kind)
		}
		if it.ID != c.id {
			t.Errorf("%q: ID = %q, erwartet %q", c.name, it.ID, c.id)
		}
		if c.url != "" && it.URL != c.url {
			t.Errorf("%q: URL = %q, erwartet %q", c.name, it.URL, c.url)
		}
	}
	if it := byName["MSIX Ding"]; !strings.Contains(it.URL, "apps.microsoft.com/search") {
		t.Errorf("MSIX-App ohne Produkt-ID braucht eine Store-Suche, hat %q", it.URL)
	}
	if it := byName["Detroit: Become Human"]; it.Version != "" {
		t.Errorf("Version %q sollte als leerer Wert erscheinen", it.Version)
	}
}

func TestBuildPrefersVerifiedMappingOverWinget(t *testing.T) {
	res := Build([]model.App{{Name: "opencode", WingetID: "Anomaly.OpenCode.Desktop"}}, testTable())
	if len(res.Items) != 1 {
		t.Fatalf("%d Einträge", len(res.Items))
	}
	if res.Items[0].Kind != Manual || res.Items[0].URL != "https://opencode.ai" {
		t.Errorf("geprüfter Eintrag muss gewinnen, bekam %+v", res.Items[0])
	}
}

func TestBuildDeduplicatesProducts(t *testing.T) {
	res := Build([]model.App{
		{Name: "7-Zip 26.06 (x64)", Version: "26.06", WingetID: "7zip.7zip"},
		{Name: "7-Zip 25.01 (x64)", Version: "25.01", WingetID: "7ZIP.7ZIP"},
	}, nil)
	if len(res.Items) != 1 {
		t.Fatalf("%d Einträge, erwartet 1 (gleiche winget-ID)", len(res.Items))
	}
}

func TestWriteOutputs(t *testing.T) {
	dir := t.TempDir()
	res := Result{
		Items: []Item{
			{Name: "7-Zip", Kind: Winget, ID: "7zip.7zip"},
			{Name: "7-Zip (dup)", Kind: Winget, ID: "7ZIP.7ZIP"},
			{Name: "PDF24", Kind: Store, ID: "XPFD51H3VQZFM0", URL: "https://apps.microsoft.com/detail/XPFD51H3VQZFM0"},
			{Name: "Detroit", Kind: Steam, ID: "1222140", URL: "steam://install/1222140"},
			{Name: "Handbuch", Kind: Manual, URL: "https://example.com/download"},
			{Name: "Rätsel", Kind: Unknown},
		},
		Skipped: []Skipped{{Name: "Microsoft .NET Runtime", Reason: ".NET Runtime (system component)"}},
	}
	opts := WriteOptions{
		Dir: dir, Computer: "TESTPC",
		Now:     time.Date(2026, 11, 25, 21, 0, 0, 0, time.UTC),
		Version: "0.1.0-test",
	}
	sum, err := Write(res, opts)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Winget != 2 || sum.Store != 1 || sum.Steam != 1 || sum.Manual != 1 || sum.Unknown != 1 {
		t.Errorf("Summary = %+v", sum)
	}

	cmd := readText(t, filepath.Join(dir, "winget-install.cmd"))
	if n := strings.Count(cmd, `call :install "7zip.7zip"`); n != 1 {
		t.Errorf("%d winget-Aufrufe für dieselbe ID, erwartet 1", n)
	}
	for _, want := range []string{
		// Die Vorprüfung muss auf "genau 0" lauten: winget meldet "nicht
		// gefunden" mit -1978335212, und dieser Wert ist kleiner als 1.
		"if %errorlevel% equ 0 (",
		"if not %errorlevel% equ 0 (",
		"--source winget",
		"set /a FAILED+=1",
		"if not defined CFGBACKUP_NO_PAUSE pause",
		"exit /b %FAILED%",
	} {
		if !strings.Contains(cmd, want) {
			t.Errorf("cmd enthält %q nicht", want)
		}
	}
	for _, bad := range []string{"if not errorlevel 1", "if errorlevel 1"} {
		if strings.Contains(cmd, bad) {
			t.Errorf("cmd enthält die falsche Fehlerprüfung %q", bad)
		}
	}
	if strings.Contains(cmd, "XPFD51H3VQZFM0") {
		t.Error("Store-Paket darf nicht im winget-Skript landen")
	}
	if strings.Count(cmd, "\n") != strings.Count(cmd, "\r\n") {
		t.Error("cmd nutzt nicht durchgehend CRLF")
	}
	for i := 0; i < len(cmd); i++ {
		if cmd[i] >= 0x80 {
			t.Fatalf("cmd enthält Nicht-ASCII-Byte 0x%02x an Position %d", cmd[i], i)
		}
	}

	md := readText(t, filepath.Join(dir, "manual-install.md"))
	for _, want := range []string{
		"## Microsoft Store",
		"https://apps.microsoft.com/detail/XPFD51H3VQZFM0",
		"steam://install/1222140",
		"[Download](https://example.com/download)",
		"## No known source",
		"duckduckgo.com",
		"TESTPC",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("Markdown enthält %q nicht", want)
		}
	}

	data, err := os.ReadFile(filepath.Join(dir, "programs.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Counts   map[string]int `json:"counts"`
		Programs []Item         `json:"programs"`
		Skipped  []Skipped      `json:"skipped"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("programs.json: %v", err)
	}
	if doc.Counts["total"] != 6 || doc.Counts["skipped"] != 1 || doc.Counts["winget"] != 2 {
		t.Errorf("Counts = %v", doc.Counts)
	}
}

func readText(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
