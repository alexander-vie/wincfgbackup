//go:build !windows

package capture

import (
	"errors"

	"cfgbackup/internal/model"
)

// readARP ist auf Systemen ohne Windows-Registry nicht verfügbar. `capture`
// liefert dort nur, was `winget` beisteuert (in der Praxis nichts).
func readARP() ([]model.App, error) {
	return nil, errors.New("registry capture is only available on Windows")
}
