//go:build windows

package apps

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// wingetAvailable meldet, ob winget benutzt werden kann. Die Tests brauchen es
// für die Vorprüfung "schon installiert?" und für einen bewusst unbekannten
// Paketnamen; ein Fake als winget.cmd funktioniert nicht, weil cmd.exe bei einem
// ohne "call" aufgerufenen Skript nicht zurückkehrt.
func wingetAvailable(t *testing.T) string {
	t.Helper()
	path, err := exec.LookPath("winget")
	if err != nil {
		t.Skip("winget not in PATH, idempotency test skipped")
	}
	return path
}

// TestCmdScriptSkipsInstalledPackage belegt den Kern der Idempotenz: ein Paket,
// das nachweislich installiert ist, wird nicht angefasst.
func TestCmdScriptSkipsInstalledPackage(t *testing.T) {
	wingetAvailable(t)

	dir := t.TempDir()
	res := Result{Items: []Item{{Name: "7-Zip", Kind: Winget, ID: "7zip.7zip"}}}
	if _, err := Write(res, WriteOptions{Dir: dir, Computer: "TESTPC", Now: time.Now(), Version: "test"}); err != nil {
		t.Fatal(err)
	}

	out, err := runScript(t, filepath.Join(dir, "winget-install.cmd"))
	if err != nil {
		t.Fatalf("Skript fehlgeschlagen: %v\n%s", err, out)
	}
	if !strings.Contains(out, "[skip]    7zip.7zip") {
		t.Errorf("installiertes Paket nicht übersprungen:\n%s", out)
	}
	if strings.Contains(out, "[install]") {
		t.Errorf("installiertes Paket sollte nicht installiert werden:\n%s", out)
	}
}

// TestCmdScriptFailsForUnknownPackage ist der Gegenbeweis zum eigentlichen
// Fehler: winget meldet "nicht gefunden" mit -1978335212. Ein Skript, das auf
// "errorlevel 1" prüft, hält diesen negativen Wert für "kleiner als 1" und
// überspringt das Paket — es würde nichts installieren und trotzdem Erfolg
// melden. Deshalb muss hier [failed] und Exit-Code 1 kommen.
func TestCmdScriptFailsForUnknownPackage(t *testing.T) {
	wingetAvailable(t)

	dir := t.TempDir()
	res := Result{Items: []Item{{Name: "Gibt es nicht", Kind: Winget, ID: "cfgbackup.NoSuchPackage.Quux"}}}
	if _, err := Write(res, WriteOptions{Dir: dir, Computer: "TESTPC", Now: time.Now(), Version: "test"}); err != nil {
		t.Fatal(err)
	}

	out, err := runScript(t, filepath.Join(dir, "winget-install.cmd"))
	if err == nil {
		t.Fatalf("unbekanntes Paket als Erfolg gemeldet:\n%s", out)
	}
	if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 1 {
		t.Errorf("Exit-Code = %v, erwartet 1", err)
	}
	if !strings.Contains(out, "[install] cfgbackup.NoSuchPackage.Quux") {
		t.Errorf("unbekanntes Paket nicht als Installation erkannt:\n%s", out)
	}
	if !strings.Contains(out, "[failed]  cfgbackup.NoSuchPackage.Quux") {
		t.Errorf("Fehlermeldung fehlt:\n%s", out)
	}
	if !strings.Contains(out, "1 package(s) failed") {
		t.Errorf("Fehlerzähler fehlt:\n%s", out)
	}
}

func runScript(t *testing.T, path string) (string, error) {
	t.Helper()
	cmd := exec.Command("cmd.exe", "/c", path)
	cmd.Env = append(cmd.Environ(), "CFGBACKUP_NO_PAUSE=1")
	out, err := cmd.CombinedOutput()
	return string(out), err
}
