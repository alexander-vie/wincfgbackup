//go:build windows

package regbackup

import (
	"fmt"
	"sort"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// ListVendors liefert die exportierbaren Top-Level-Zweige unter HKCU\Software.
func ListVendors() ([]string, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software`, registry.READ|registry.WOW64_64KEY)
	if err != nil {
		return nil, fmt.Errorf("open HKCU\\Software: %w", err)
	}
	defer k.Close()

	names, err := k.ReadSubKeyNames(-1)
	if err != nil {
		return nil, fmt.Errorf("read HKCU\\Software: %w", err)
	}

	out := make([]string, 0, len(names))
	for _, n := range names {
		if strings.TrimSpace(n) == "" || IsSystemVendor(n) {
			continue
		}
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i]) < strings.ToLower(out[j]) })
	return out, nil
}
