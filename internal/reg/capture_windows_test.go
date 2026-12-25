//go:build windows

package reg

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"syscall"
	"testing"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

var (
	testAdvapi32      = syscall.NewLazyDLL("advapi32.dll")
	testRegSetValueEx = testAdvapi32.NewProc("RegSetValueExW")
)

// setRegNone schreibt REG_NONE (nur der Name zählt — z. B. OpenWithProgids).
func setRegNone(k registry.Key, name string) error {
	n, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	r, _, _ := testRegSetValueEx.Call(uintptr(k), uintptr(unsafe.Pointer(n)), 0, 0, 0, 0)
	if r != 0 {
		return syscall.Errno(r)
	}
	return nil
}

// TestRoundTripRegImport ist der eigentliche Beweis: ein Zweig wird mit allen
// Werttypen angelegt, exportiert, gelöscht, mit reg.exe importiert und erneut
// gelesen. Typen und Rohdaten müssen identisch sein — sonst wäre die Datei für
// den Menschen lesbar, aber nicht verlustfrei.
func TestRoundTripRegImport(t *testing.T) {
	regExe := filepath.Join(os.Getenv("SystemRoot"), "System32", "reg.exe")
	if _, err := os.Stat(regExe); err != nil {
		t.Skipf("reg.exe nicht gefunden: %v", err)
	}

	base := `Software\cfgbackup-test-` + strconv.FormatInt(time.Now().UnixNano(), 10)
	full := `HKCU\` + base
	defer exec.Command(regExe, "delete", full, "/f").Run()

	k, _, err := registry.CreateKey(registry.CURRENT_USER, base, registry.ALL_ACCESS)
	if err != nil {
		t.Fatalf("Testzweig anlegen: %v", err)
	}
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(k.SetStringValue("", "Standardwert"))
	must(k.SetStringValue("citat", `C:\Temp\"x"`+" Grüße"))
	must(k.SetExpandStringValue("expand", `%USERPROFILE%\Daten`))
	must(k.SetStringsValue("multi", []string{"eins", "zwei"}))
	must(k.SetDWordValue("dword", 10))
	must(k.SetQWordValue("qword", 1<<40+7))
	must(k.SetBinaryValue("bin", []byte{0x00, 0xDE, 0xAD, 0xFF}))
	if err := setRegNone(k, "none"); err != nil {
		t.Fatalf("REG_NONE setzen: %v", err)
	}
	sub, _, err := registry.CreateKey(k, "Unter Schlüssel", registry.ALL_ACCESS)
	if err != nil {
		t.Fatalf("Unterschlüssel: %v", err)
	}
	must(sub.SetStringValue("inner", "wert"))
	sub.Close()
	k.Close()

	before, warnings, err := CaptureHKCU(base)
	if err != nil {
		t.Fatalf("Capture: %v", err)
	}
	if len(warnings) > 0 {
		t.Logf("Warnungen: %v", warnings)
	}
	if got := CountValues(before); got < 9 {
		t.Fatalf("%d Werte erfasst, erwartet mindestens 9", got)
	}

	file := filepath.Join(t.TempDir(), "roundtrip.reg")
	if err := WriteFile(file, []Key{before}); err != nil {
		t.Fatal(err)
	}

	if out, err := exec.Command(regExe, "delete", full, "/f").CombinedOutput(); err != nil {
		t.Fatalf("Testzweig löschen: %v\n%s", err, out)
	}
	// Zwischenkontrolle: der Zweig ist wirklich weg.
	if _, _, err := CaptureHKCU(base); err == nil {
		t.Fatal("Testzweig existiert nach dem Löschen noch")
	}

	if out, err := exec.Command(regExe, "import", file).CombinedOutput(); err != nil {
		t.Fatalf("reg import: %v\n%s", err, out)
	}
	after, _, err := CaptureHKCU(base)
	if err != nil {
		t.Fatalf("Capture nach Import: %v", err)
	}

	if !reflect.DeepEqual(before, after) {
		t.Errorf("Rundlauf nicht verlustfrei.\nvorher:  %#v\nnachher: %#v", before, after)
	}
}

// dump macht die Werte bei einem Fehlschlag lesbar (Rohbytes als UTF-16-Text
// bzw. Hex).
func dump(k Key) string {
	s := k.Path + " "
	for _, v := range k.Values {
		s += "[" + v.Name + " " + TypeName(v.Type) + " "
		if v.Type == String || v.Type == ExpandString {
			if len(v.Data)%2 == 0 {
				u := make([]uint16, len(v.Data)/2)
				for i := range u {
					u[i] = uint16(v.Data[i*2]) | uint16(v.Data[i*2+1])<<8
				}
				s += strconv.Quote(string(utf16.Decode(u)))
			}
		} else {
			s += strconv.Quote(string(v.Data))
		}
		s += "] "
	}
	for _, sub := range k.SubKeys {
		s += "{" + dump(sub) + "}"
	}
	return s
}
