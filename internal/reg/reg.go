// Package reg liest Registry-Teilbäume typentreu und schreibt sie als
// .reg-Dateien, die Windows mit einem Doppelklick importiert.
//
// Bewusste Entscheidungen:
//   - Werte werden als Rohdaten (Typ + Bytes) gehalten. So bleibt auch ein
//     ausgefallener Typ (REG_LINK, REG_RESOURCE_LIST, …) erhalten.
//   - Textwerte werden lesbar geschrieben, wenn das gefahrlos geht; sonst als
//     hex(1)/hex(2). Ein Import ergibt in beiden Fällen dieselben Bytes.
//   - Exportiert wird ausschließlich HKEY_CURRENT_USER.
package reg

import (
	"fmt"
	"strings"
)

// Registry-Werttypen (WINNT.H). Nur die, die im Export vorkommen können.
const (
	None                     uint32 = 0
	String                   uint32 = 1
	ExpandString             uint32 = 2
	Binary                   uint32 = 3
	DWord                    uint32 = 4
	DWordBigEndian           uint32 = 5
	Link                     uint32 = 6
	MultiString              uint32 = 7
	ResourceList             uint32 = 8
	FullResourceDescriptor   uint32 = 9
	ResourceRequirementsList uint32 = 10
	QWord                    uint32 = 11
)

// Value ist ein einzelner Registry-Wert, typentreu als Rohdaten.
type Value struct {
	Name string `json:"name"`
	Type uint32 `json:"type"`
	Data []byte `json:"data,omitempty"`
}

// Key ist ein Registry-Zweig mit Werten und Unterzweigen.
type Key struct {
	Hive    string  `json:"hive"` // immer "HKCU"
	Path    string  `json:"path"` // z. B. "Software\Hersteller\Produkt"
	Values  []Value `json:"values,omitempty"`
	SubKeys []Key   `json:"subKeys,omitempty"`
}

// TypeName liefert den Windows-Namen eines Werttyps.
func TypeName(t uint32) string {
	switch t {
	case None:
		return "REG_NONE"
	case String:
		return "REG_SZ"
	case ExpandString:
		return "REG_EXPAND_SZ"
	case Binary:
		return "REG_BINARY"
	case DWord:
		return "REG_DWORD"
	case DWordBigEndian:
		return "REG_DWORD_BIG_ENDIAN"
	case Link:
		return "REG_LINK"
	case MultiString:
		return "REG_MULTI_SZ"
	case ResourceList:
		return "REG_RESOURCE_LIST"
	case FullResourceDescriptor:
		return "REG_FULL_RESOURCE_DESCRIPTOR"
	case ResourceRequirementsList:
		return "REG_RESOURCE_REQUIREMENTS_LIST"
	case QWord:
		return "REG_QWORD"
	default:
		return fmt.Sprintf("REG_UNKNOWN(%d)", t)
	}
}

// CountKeys zählt einen Zweig inklusive aller Unterzweige.
func CountKeys(k Key) int {
	n := 1
	for _, s := range k.SubKeys {
		n += CountKeys(s)
	}
	return n
}

// CountValues zählt alle Werte inklusive Unterzweige.
func CountValues(k Key) int {
	n := len(k.Values)
	for _, s := range k.SubKeys {
		n += CountValues(s)
	}
	return n
}

// Size ist die ungefähre Nutzlast eines Zweigs (Namen + Rohdaten).
func Size(k Key) int64 {
	var n int64
	for _, v := range k.Values {
		n += int64(len(v.Name) + len(v.Data))
	}
	for _, s := range k.SubKeys {
		n += Size(s)
	}
	return n
}

// Flatten liefert alle Zweige in Dokumentreihenfolge (Vater vor Kindern).
func Flatten(keys []Key) []Key {
	var out []Key
	var walk func(Key)
	walk = func(k Key) {
		out = append(out, k)
		for _, s := range k.SubKeys {
			walk(s)
		}
	}
	for _, k := range keys {
		walk(k)
	}
	return out
}

// FullPath liefert "HKEY_CURRENT_USER\Software\…" für die .reg-Kopfzeile.
func FullPath(k Key) string {
	root := "HKEY_CURRENT_USER"
	switch strings.ToUpper(k.Hive) {
	case "HKCU", "HKEY_CURRENT_USER":
		root = "HKEY_CURRENT_USER"
	}
	if k.Path == "" {
		return root
	}
	return root + `\` + strings.TrimPrefix(k.Path, `\`)
}
