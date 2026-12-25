package reg

import (
	"bytes"
	"encoding/binary"
	"os"
	"strings"
	"testing"
	"unicode/utf16"
)

// utf16z erzeugt REG_SZ-Rohdaten: UTF-16LE mit abschließendem NUL.
func utf16z(s string) []byte {
	u := utf16.Encode([]rune(s))
	b := make([]byte, 0, len(u)*2+2)
	for _, r := range u {
		b = append(b, byte(r), byte(r>>8))
	}
	return append(b, 0, 0)
}

func TestValueLines(t *testing.T) {
	cases := []struct {
		name string
		v    Value
		want []string
	}{
		{
			name: "default value",
			v:    Value{Name: "", Type: String, Data: utf16z("abc")},
			want: []string{`@="abc"`},
		},
		{
			name: "backslash and quote",
			v:    Value{Name: "path", Type: String, Data: utf16z(`C:\Temp\"x"`)},
			want: []string{`"path"="C:\\Temp\\\"x\""`},
		},
		{
			name: "unicode",
			v:    Value{Name: "u", Type: String, Data: utf16z("Grüße")},
			want: []string{`"u"="Grüße"`},
		},
		{
			name: "empty string",
			v:    Value{Name: "e", Type: String, Data: []byte{0, 0}},
			want: []string{`"e"=""`},
		},
		{
			name: "string without terminator goes hex",
			v:    Value{Name: "x", Type: String, Data: []byte{'a', 0}},
			want: []string{`"x"=hex(1):61,00`},
		},
		{
			name: "string with newline goes hex",
			v:    Value{Name: "nl", Type: String, Data: utf16z("a\r\nb")},
			want: []string{`"nl"=hex(1):61,00,0d,00,0a,00,62,00,00,00`},
		},
		{
			name: "expand string stays typed",
			v:    Value{Name: "e", Type: ExpandString, Data: utf16z("%USERPROFILE%")},
			want: []string{
				`"e"=hex(2):25,00,55,00,53,00,45,00,52,00,50,00,52,00,4f,00,46,00,49,00,4c,00,45,00,25,\`,
				`  00,00,00`,
			},
		},
		{
			name: "dword",
			v:    Value{Name: "n", Type: DWord, Data: []byte{0x0a, 0, 0, 0}},
			want: []string{`"n"=dword:0000000a`},
		},
		{
			name: "qword",
			v:    Value{Name: "q", Type: QWord, Data: []byte{1, 0, 0, 0, 0, 0, 0, 0}},
			want: []string{`"q"=hex(b):01,00,00,00,00,00,00,00`},
		},
		{
			name: "multi string",
			v: Value{Name: "m", Type: MultiString, Data: []byte{
				0x61, 0x00, 0x00, 0x00, 0x62, 0x00, 0x00, 0x00, 0x00, 0x00,
			}},
			want: []string{`"m"=hex(7):61,00,00,00,62,00,00,00,00,00`},
		},
		{
			name: "binary",
			v:    Value{Name: "b", Type: Binary, Data: []byte{0xde, 0xad}},
			want: []string{`"b"=hex:de,ad`},
		},
		{
			name: "none",
			v:    Value{Name: "x", Type: None},
			want: []string{`"x"=hex(0):`},
		},
		{
			name: "unknown type",
			v:    Value{Name: "x", Type: 42, Data: []byte{1}},
			want: []string{`"x"=hex(42):01`},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := valueLines(c.v)
			if len(got) != len(c.want) {
				t.Fatalf("Zeilen = %q, erwartet %q", got, c.want)
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Errorf("Zeile %d = %q, erwartet %q", i, got[i], c.want[i])
				}
			}
		})
	}
}

func TestHexWrapping(t *testing.T) {
	data := make([]byte, 60)
	for i := range data {
		data[i] = byte(i)
	}
	lines := prefixHex(`"x"=hex:`, data)
	if len(lines) != 3 {
		t.Fatalf("%d Zeilen, erwartet 3", len(lines))
	}
	for i := 0; i < len(lines)-1; i++ {
		if !strings.HasSuffix(lines[i], `\`) {
			t.Errorf("Zeile %d ohne Fortsetzungszeichen: %q", i, lines[i])
		}
	}
	if strings.HasSuffix(lines[len(lines)-1], `\`) {
		t.Error("letzte Zeile darf kein Fortsetzungszeichen haben")
	}
	if !strings.HasPrefix(lines[0], `"x"=hex:00,01`) {
		t.Errorf("erste Zeile = %q", lines[0])
	}
}

func TestTextStructure(t *testing.T) {
	keys := []Key{{
		Hive:   "HKCU",
		Path:   `Software\Test`,
		Values: []Value{{Name: "a", Type: String, Data: utf16z("b")}},
		SubKeys: []Key{{
			Hive:   "HKCU",
			Path:   `Software\Test\Sub`,
			Values: []Value{{Name: "c", Type: String, Data: utf16z("d")}},
		}},
	}}
	got := Text(keys)
	want := Header + "\r\n" +
		"\r\n[HKEY_CURRENT_USER\\Software\\Test]\r\n\"a\"=\"b\"\r\n" +
		"\r\n[HKEY_CURRENT_USER\\Software\\Test\\Sub]\r\n\"c\"=\"d\"\r\n"
	if got != want {
		t.Fatalf("Text:\n%q\nerwartet:\n%q", got, want)
	}
}

func TestTextWithComment(t *testing.T) {
	got := TextWithComment("erste Zeile\nzweite Zeile", []Key{{Hive: "HKCU", Path: "Environment"}})
	if !strings.Contains(got, "\r\n; erste Zeile\r\n; zweite Zeile\r\n") {
		t.Errorf("Kommentar fehlt oder ist falsch formatiert:\n%q", got)
	}
}

func TestWriteFileIsUTF16LEWithCRLF(t *testing.T) {
	path := t.TempDir() + `\test.reg`
	keys := []Key{{Hive: "HKCU", Path: "Environment",
		Values: []Value{{Name: "x", Type: String, Data: utf16z("ä")}}}}
	if err := WriteFile(path, keys); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 2 || data[0] != 0xFF || data[1] != 0xFE {
		t.Fatalf("kein UTF-16LE-BOM: % x", data[:min(4, len(data))])
	}
	if len(data)%2 != 0 {
		t.Fatalf("ungerade Byteanzahl: %d", len(data))
	}
	u := make([]uint16, (len(data)-2)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(data[2+i*2:])
	}
	text := string(utf16.Decode(u))
	if text != Text(keys) {
		t.Errorf("Dateiinhalt weicht ab:\n%q", text)
	}
	if strings.Count(text, "\n") != strings.Count(text, "\r\n") {
		t.Error("nicht alle Zeilenenden sind CRLF")
	}
	if !bytes.Contains([]byte(text), []byte("ä")) {
		t.Error("Umlaut nicht enthalten")
	}
}
