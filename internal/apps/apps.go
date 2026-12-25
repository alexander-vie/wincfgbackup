// Package apps baut aus dem erfassten Inventar die beiden Installationslisten:
// eine winget-Stapeldatei für alles Automatische und eine Markdown-Datei mit
// Links für den manuellen Rest.
//
// Systembestandteile (Runtimes, Redistributables, Windows-Apps, Treiber) werden
// vorher aussortiert und mit Begründung im Report geführt.
package apps

import (
	"sort"
	"strings"

	"cfgbackup/internal/classify"
	"cfgbackup/internal/mapping"
	"cfgbackup/internal/model"
)

// Kind ist die Art der Wiederherstellung.
type Kind string

const (
	Winget  Kind = "winget"  // winget install
	Store   Kind = "store"   // Microsoft Store
	Steam   Kind = "steam"   // steam://install
	Manual  Kind = "manual"  // Download-Link
	Unknown Kind = "unknown" // keine Quelle bekannt
)

// Item ist ein Programm in der Installationsliste.
type Item struct {
	Name      string `json:"name"`
	Version   string `json:"version,omitempty"`
	Publisher string `json:"publisher,omitempty"`
	Kind      Kind   `json:"kind"`
	ID        string `json:"id,omitempty"`  // winget-ID, Store-Produkt-ID, Steam-App-ID
	URL       string `json:"url,omitempty"` // Download-/Store-/Steam-Link
	Note      string `json:"note,omitempty"`
}

// Skipped ist ein bewusst ausgelassenes Programm.
type Skipped struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// Result ist die aufbereitete Liste.
type Result struct {
	Items   []Item
	Skipped []Skipped
}

// Build sortiert das Inventar in wiederherstellbare Programme und
// Systembestandteile. table darf nil sein.
func Build(installed []model.App, table *mapping.Table) Result {
	var res Result
	seen := map[string]bool{}

	for _, a := range installed {
		if reason := classify.SkipReason(a); reason != "" {
			res.Skipped = append(res.Skipped, Skipped{Name: a.Name, Reason: reason})
			continue
		}

		var e *mapping.Entry
		if table != nil {
			e = table.Lookup(a)
		}
		if e != nil && e.Source.Type == model.SourceSkip {
			reason := e.Source.Note
			if reason == "" {
				reason = "intentionally skipped (mapping table)"
			}
			res.Skipped = append(res.Skipped, Skipped{Name: a.Name, Reason: reason})
			continue
		}

		it := itemFor(a, e)
		key := string(it.Kind) + "|" + strings.ToLower(firstNonEmpty(it.ID, it.Name))
		if seen[key] {
			continue
		}
		seen[key] = true
		res.Items = append(res.Items, it)
	}

	sort.Slice(res.Items, func(i, j int) bool {
		a, b := res.Items[i], res.Items[j]
		if a.Kind != b.Kind {
			return kindOrder(a.Kind) < kindOrder(b.Kind)
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	sort.Slice(res.Skipped, func(i, j int) bool {
		return strings.ToLower(res.Skipped[i].Name) < strings.ToLower(res.Skipped[j].Name)
	})
	return res
}

func kindOrder(k Kind) int {
	switch k {
	case Winget:
		return 0
	case Store:
		return 1
	case Steam:
		return 2
	case Manual:
		return 3
	default:
		return 4
	}
}

// itemFor wählt die beste verfügbare Quelle. Reihenfolge:
//
//  1. geprüfter Mapping-Eintrag (überstimmt auch eine falsche winget-ID)
//  2. Store-App aus `winget list` (source=msstore)
//  3. echte winget-ID aus `winget list`
//  4. Steam-Spiel (ARP-Schlüssel "Steam App N")
//  5. MSIX-/Store-Paket ohne Produkt-ID
//  6. ungeprüfter Mapping-Eintrag
//  7. Produktseite aus ARP (URLInfoAbout)
//  8. keine Quelle
func itemFor(a model.App, e *mapping.Entry) Item {
	base := Item{Name: a.Name, Version: cleanVersion(a.Version), Publisher: a.Publisher}

	if e != nil && e.Verified != nil {
		if it, ok := fromTable(base, a, e.Source); ok {
			return it
		}
	}
	if a.WingetSource == "msstore" && a.HasWingetID() {
		base.Kind = Store
		base.ID = a.WingetID
		base.URL = storeProductURL(a.WingetID)
		return base
	}
	if a.HasWingetID() {
		base.Kind = Winget
		base.ID = a.WingetID
		return base
	}
	if id := a.SteamAppID(); id != "" {
		base.Kind = Steam
		base.ID = id
		base.URL = "steam://install/" + id
		return base
	}
	if a.IsMSIX() {
		base.Kind = Store
		base.ID = a.MSIXPackage()
		base.URL = storeSearchURL(a.Name)
		return base
	}
	if e != nil {
		if it, ok := fromTable(base, a, e.Source); ok {
			return it
		}
	}
	if u := normalizeURL(a.URL); u != "" {
		base.Kind = Manual
		base.URL = u
		return base
	}
	base.Kind = Unknown
	return base
}

func fromTable(base Item, a model.App, s model.Source) (Item, bool) {
	switch s.Type {
	case model.SourceWinget:
		base.Kind = Winget
		base.ID = s.Package
		return base, true
	case model.SourceMSStore:
		base.Kind = Store
		base.ID = s.ProductID
		base.URL = storeProductURL(s.ProductID)
		return base, true
	case model.SourceSteam:
		base.Kind = Steam
		base.ID = s.AppID
		base.URL = "steam://install/" + s.AppID
		return base, true
	case model.SourceURL:
		base.Kind = Manual
		base.URL = normalizeURL(s.URL)
		base.Note = s.Note
		return base, true
	case model.SourceManual:
		base.Kind = Manual
		base.URL = normalizeURL(a.URL)
		base.Note = s.Note
		return base, true
	}
	return base, false
}

// cleanVersion entfernt "Unknown" & Co., damit die Tabellen lesbar bleiben.
func cleanVersion(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "unknown", "unbekannt", "n/a":
		return ""
	}
	return v
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
