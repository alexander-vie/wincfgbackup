//go:build windows

package reg

import (
	"fmt"
	"sort"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// maxDepth schützt vor pathologischen Bäumen; echte Programmschlüssel sind
// deutlich flacher.
const maxDepth = 32

// CaptureHKCU liest einen Zweig unter HKEY_CURRENT_USER vollständig (Werte und
// Unterzweige). Nicht lesbare Unterschlüssel werden als Warnung gemeldet, nicht
// verschwiegen.
func CaptureHKCU(path string) (Key, []string, error) {
	var warnings []string
	k, err := capture(registry.CURRENT_USER, "HKCU", path, 0, &warnings)
	return k, warnings, err
}

func capture(root registry.Key, hive, path string, depth int, warnings *[]string) (Key, error) {
	k := Key{Hive: hive, Path: path}
	if depth > maxDepth {
		*warnings = append(*warnings, fmt.Sprintf("%s: maximum depth reached, remainder skipped", path))
		return k, nil
	}
	key, err := registry.OpenKey(root, path, registry.READ|registry.WOW64_64KEY)
	if err != nil {
		return k, err
	}
	defer key.Close()

	if names, err := key.ReadValueNames(-1); err != nil {
		*warnings = append(*warnings, fmt.Sprintf("%s: values not readable: %v", path, err))
	} else {
		sort.Slice(names, func(i, j int) bool {
			if names[i] == "" {
				return true
			}
			if names[j] == "" {
				return false
			}
			return strings.ToLower(names[i]) < strings.ToLower(names[j])
		})
		for _, n := range names {
			typ, data, err := readRaw(key, n)
			if err != nil {
				*warnings = append(*warnings, fmt.Sprintf("%s\\%s: value not readable: %v", path, n, err))
				continue
			}
			k.Values = append(k.Values, Value{Name: n, Type: typ, Data: data})
		}
	}

	if subs, err := key.ReadSubKeyNames(-1); err != nil {
		*warnings = append(*warnings, fmt.Sprintf("%s: subkeys not readable: %v", path, err))
	} else {
		sort.Slice(subs, func(i, j int) bool {
			return strings.ToLower(subs[i]) < strings.ToLower(subs[j])
		})
		for _, s := range subs {
			child, cerr := capture(root, hive, path+`\`+s, depth+1, warnings)
			if cerr != nil {
				*warnings = append(*warnings, fmt.Sprintf("%s\\%s: not readable: %v", path, s, cerr))
				continue
			}
			k.SubKeys = append(k.SubKeys, child)
		}
	}
	return k, nil
}

// readRaw liest Typ und Rohdaten eines Werts. GetValue liefert mit nil-Puffer
// nur die Größe; deshalb zwei Aufrufe. Ein leerer Wert (REG_NONE) hat Größe 0
// und behält trotzdem seinen Typ.
func readRaw(key registry.Key, name string) (uint32, []byte, error) {
	n, typ, err := key.GetValue(name, nil)
	if err != nil {
		return 0, nil, err
	}
	if n == 0 {
		return typ, nil, nil
	}
	data := make([]byte, n)
	if _, _, err := key.GetValue(name, data); err != nil {
		return 0, nil, err
	}
	return typ, data, nil
}
