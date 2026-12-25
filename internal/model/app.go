// Package model enthält die Typen, die das Werkzeug von der Maschine liest.
//
// Bewusst frei von Windows-Abhängigkeiten: alles hier ist ohne laufendes
// Windows testbar.
package model

import (
	"regexp"
	"strings"
)

// App ist ein installiertes Programm, so wie die Erfassung es sieht.
type App struct {
	Name        string `json:"name"`
	Version     string `json:"version,omitempty"`         // DisplayVersion, unnormalisiert
	Publisher   string `json:"publisher,omitempty"`       //
	RegistryKey string `json:"registryKey,omitempty"`     // ARP-Schlüssel, z. B. "Steam App 1222140"
	WingetID    string `json:"wingetId,omitempty"`        // leer, wenn winget keine Zuordnung hat
	InstallRoot string `json:"installLocation,omitempty"` // InstallLocation aus ARP
	URL         string `json:"url,omitempty"`             // URLInfoAbout aus ARP
	// WingetSource ist "winget" oder "msstore", wenn die ID aus `winget list`
	// stammt. Leer bei ARP-/MSIX-Kennungen.
	WingetSource string `json:"wingetSource,omitempty"`
}

// ARP- und MSIX-Präfixe, die die Erfassung in das ID-Feld schreibt, wenn winget
// kein Paket kennt. Solche Werte sind keine installierbaren winget-IDs.
const (
	prefixARP  = "ARP\\"
	prefixMSIX = "MSIX\\"
)

// HasWingetID meldet, ob die ID wirklich von winget stammt.
func (a App) HasWingetID() bool {
	id := strings.ToUpper(a.WingetID)
	return a.WingetID != "" &&
		!strings.HasPrefix(id, prefixARP) &&
		!strings.HasPrefix(id, prefixMSIX)
}

// IsMSIX meldet, ob der Eintrag eine MSIX-/Store-App ist.
func (a App) IsMSIX() bool {
	return strings.HasPrefix(strings.ToUpper(a.WingetID), prefixMSIX)
}

// MSIXPackage liefert den MSIX-Paketnamen ohne Präfix (leer, wenn keine MSIX-App).
func (a App) MSIXPackage() string {
	if !a.IsMSIX() {
		return ""
	}
	return a.WingetID[len(prefixMSIX):]
}

var reSteamApp = regexp.MustCompile(`(?i)Steam App (\d+)`)

// SteamAppID liest die Steam-App-ID aus dem ARP-Schlüssel (leer, wenn keine).
func (a App) SteamAppID() string {
	for _, s := range []string{a.RegistryKey, a.WingetID} {
		if m := reSteamApp.FindStringSubmatch(s); m != nil {
			return m[1]
		}
	}
	return ""
}
