package reg

import (
	"encoding/binary"
	"fmt"
	"os"
	"strings"
	"unicode/utf16"
)

// Header ist die erste Zeile jeder .reg-Datei (Format 5.00 = Windows 2000+,
// UTF-16LE).
const Header = "Windows Registry Editor Version 5.00"

// Text erzeugt den Inhalt einer .reg-Datei als Text (CRLF). Die Datei selbst
// wird als UTF-16LE mit BOM geschrieben.
func Text(keys []Key) string { return TextWithComment("", keys) }

// TextWithComment stellt eine Kommentarzeile hinter die Kopfzeile. Regedit
// ignoriert Zeilen, die mit ';' beginnen.
func TextWithComment(comment string, keys []Key) string {
	var b strings.Builder
	b.WriteString(Header)
	b.WriteString("\r\n")
	if comment != "" {
		b.WriteString("\r\n")
		for _, line := range strings.Split(strings.ReplaceAll(comment, "\r\n", "\n"), "\n") {
			b.WriteString("; ")
			b.WriteString(line)
			b.WriteString("\r\n")
		}
	}
	for _, k := range Flatten(keys) {
		b.WriteString("\r\n[")
		b.WriteString(FullPath(k))
		b.WriteString("]\r\n")
		for _, v := range k.Values {
			for _, line := range valueLines(v) {
				b.WriteString(line)
				b.WriteString("\r\n")
			}
		}
	}
	return b.String()
}

// WriteFile schreibt Zweige atomar als UTF-16LE-.reg-Datei.
func WriteFile(path string, keys []Key) error {
	return WriteFileWithComment(path, "", keys)
}

// WriteFileWithComment wie WriteFile, mit einer Kommentarzeile.
func WriteFileWithComment(path, comment string, keys []Key) error {
	text := TextWithComment(comment, keys)
	u := utf16.Encode([]rune(text))
	buf := make([]byte, 0, 2+len(u)*2)
	buf = append(buf, 0xFF, 0xFE) // UTF-16LE-BOM
	for _, r := range u {
		buf = append(buf, byte(r), byte(r>>8))
	}
	part := path + ".part"
	if err := os.WriteFile(part, buf, 0o644); err != nil {
		return err
	}
	return os.Rename(part, path)
}

// valueLines formatiert einen Wert. Lange Hex-Daten werden mit '\' umgebrochen,
// damit keine überlangen Zeilen entstehen (Regedit-Exporte tun dasselbe).
func valueLines(v Value) []string {
	name := `"` + escape(v.Name) + `"`
	if v.Name == "" {
		name = "@"
	}
	prefix := name + "="

	switch v.Type {
	case None:
		return prefixHex(prefix+"hex(0):", v.Data)
	case String:
		// Nur REG_SZ kann als lesbare Zeichenkette geschrieben werden. Alles
		// andere würde beim Import den Typ ändern.
		if s, ok := readableString(v.Data); ok {
			return []string{prefix + `"` + escape(s) + `"`}
		}
		return prefixHex(prefix+"hex(1):", v.Data)
	case ExpandString:
		return prefixHex(prefix+"hex(2):", v.Data)
	case DWord:
		if len(v.Data) == 4 {
			return []string{fmt.Sprintf("%sdword:%08x", prefix, binary.LittleEndian.Uint32(v.Data))}
		}
		return prefixHex(prefix+"hex(4):", v.Data)
	case QWord:
		if len(v.Data) == 8 {
			return prefixHex(prefix+"hex(b):", v.Data)
		}
		return prefixHex(prefix+"hex(11):", v.Data)
	case MultiString:
		return prefixHex(prefix+"hex(7):", v.Data)
	case Binary:
		return prefixHex(prefix+"hex:", v.Data)
	case DWordBigEndian:
		return prefixHex(prefix+"hex(5):", v.Data)
	case Link:
		return prefixHex(prefix+"hex(6):", v.Data)
	case ResourceList:
		return prefixHex(prefix+"hex(8):", v.Data)
	case FullResourceDescriptor:
		return prefixHex(prefix+"hex(9):", v.Data)
	case ResourceRequirementsList:
		return prefixHex(prefix+"hex(10):", v.Data)
	default:
		return prefixHex(fmt.Sprintf("%shex(%d):", prefix, v.Type), v.Data)
	}
}

// readableString decodiert einen REG_SZ/REG_EXPAND_SZ-Wert als UTF-16LE.
// Nur wenn das eindeutig und ohne Steuerzeichen gelingt, wird lesbar
// geschrieben; sonst nimmt der Aufrufer die hex-Form mit den Originalbytes.
func readableString(data []byte) (string, bool) {
	if len(data) < 2 || len(data)%2 != 0 {
		return "", false
	}
	// Ohne abschließendes UTF-16-NUL würde der Import ein NUL ergänzen und die
	// Bytes verändern — dann lieber hex.
	if data[len(data)-2] != 0 || data[len(data)-1] != 0 {
		return "", false
	}
	u := make([]uint16, len(data)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(data[i*2:])
	}
	u = u[:len(u)-1]
	rs := utf16.Decode(u)
	for _, r := range rs {
		// Regedit kann nur \\ und \" in Zeichenketten maskieren; alles andere
		// (Zeilenumbrüche, NUL, Tabulatoren) wäre nicht verlustfrei.
		if r < 0x20 || r == 0x7f {
			return "", false
		}
	}
	return string(rs), true
}

// escape maskiert die beiden Zeichen, die .reg in Zeichenketten kennt.
func escape(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	return strings.ReplaceAll(s, `"`, `\"`)
}

// hexWrapBytes ist die Anzahl Bytes pro Zeile in Hex-Werten (Regedit nutzt
// ebenfalls kurze Zeilen; das hält die Dateien diff- und lesbar).
const hexWrapBytes = 25

// prefixHex schreibt Hex-Daten mit optionalem Typ-Präfix, umgebrochen mit '\'.
func prefixHex(prefix string, data []byte) []string {
	if len(data) == 0 {
		return []string{prefix}
	}
	var lines []string
	for i := 0; i < len(data); i += hexWrapBytes {
		end := i + hexWrapBytes
		if end > len(data) {
			end = len(data)
		}
		parts := make([]string, 0, end-i)
		for _, b := range data[i:end] {
			parts = append(parts, fmt.Sprintf("%02x", b))
		}
		chunk := strings.Join(parts, ",")
		if i == 0 {
			chunk = prefix + chunk
		} else {
			chunk = "  " + chunk
		}
		lines = append(lines, chunk)
	}
	for i := 0; i < len(lines)-1; i++ {
		// Windows verlangt den Bruch nach einem Komma: "…,0f,\" + neue Zeile.
		// Ohne das Komma wird der Wert beim Import stillschweigend verworfen.
		lines[i] += `,\`
	}
	return lines
}
