package model

import "fmt"

// SourceType ist die Art der Installationsquelle. Die Reihenfolge ist die
// Auflösungsreihenfolge: der erste Treffer gewinnt.
//
// Manual und Skip sind bewusst getrennt:
//   - Manual: gehört auf den Zielrechner, aber niemand kann es automatisieren
//     (Spiel, Kaufsoftware) → Download-Link im Markdown.
//   - Skip: gehört nicht auf den Zielrechner (Treiber, Systemteil) → steht nur
//     mit Begründung im Report.
type SourceType string

const (
	SourceWinget  SourceType = "winget"
	SourceMSStore SourceType = "msstore"
	SourceSteam   SourceType = "steam"
	SourceURL     SourceType = "url"
	SourceManual  SourceType = "manual"
	SourceSkip    SourceType = "skip"
)

// VersionPolicy entscheidet, ob "aktuell" genügt oder die Hauptversion zählt.
// cfgbackup wertet das Feld nicht aus; es bleibt Teil des Tabellenformats.
type VersionPolicy string

const (
	VersionCurrent VersionPolicy = "current" // Default
	VersionMajor   VersionPolicy = "major"   // eigene Produktlinie (JDK, Python, .NET, SDK)
)

// DirStrategy ist der Weg zum Zielverzeichnis aus dem früheren
// Migrationswerkzeug. cfgbackup kopiert keine Dateien und wertet das Feld
// deshalb nicht aus; es bleibt nur für die Gültigkeit der Tabelle erhalten.
type DirStrategy string

const (
	DirDefault        DirStrategy = ""
	DirOverride       DirStrategy = "override"
	DirWingetLocation DirStrategy = "winget-location"
	DirJunction       DirStrategy = "junction"
	DirNone           DirStrategy = "none"
)

// Source beschreibt, woher ein Programm kommt, und wie es installiert wird.
type Source struct {
	Type          SourceType    `yaml:"type" json:"type"`
	Package       string        `yaml:"package,omitempty" json:"package,omitempty"`      // winget
	ProductID     string        `yaml:"product_id,omitempty" json:"productId,omitempty"` // msstore
	AppID         string        `yaml:"app_id,omitempty" json:"appId,omitempty"`         // steam
	URL           string        `yaml:"url,omitempty" json:"url,omitempty"`              // url
	Note          string        `yaml:"note,omitempty" json:"note,omitempty"`            // manual/skip: Begründung
	Args          string        `yaml:"args,omitempty" json:"args,omitempty"`            // Altbestand, wird nicht ausgewertet
	VersionPolicy VersionPolicy `yaml:"version_policy,omitempty" json:"versionPolicy,omitempty"`
	DirStrategy   DirStrategy   `yaml:"dir_strategy,omitempty" json:"dirStrategy,omitempty"`
}

// Valid prüft die Mindestanforderungen an eine Quelle. Eine Quelle ohne Ziel ist
// keine Quelle, sondern ein vergessener Eintrag.
func (s Source) Valid() error {
	switch s.Type {
	case SourceWinget:
		if s.Package == "" {
			return fmt.Errorf("source.type=winget requires source.package")
		}
	case SourceMSStore:
		if s.ProductID == "" {
			return fmt.Errorf("source.type=msstore requires source.product_id")
		}
	case SourceSteam:
		if s.AppID == "" {
			return fmt.Errorf("source.type=steam requires source.app_id")
		}
	case SourceURL:
		if s.URL == "" {
			return fmt.Errorf("source.type=url requires source.url")
		}
	case SourceManual, SourceSkip:
		if s.Note == "" {
			return fmt.Errorf("source.type=%s requires source.note (every omission must be justified)", s.Type)
		}
	default:
		return fmt.Errorf("source.type %q is unknown", s.Type)
	}

	switch s.VersionPolicy {
	case "", VersionCurrent, VersionMajor:
	default:
		return fmt.Errorf("version_policy %q is unknown (current, major)", s.VersionPolicy)
	}

	switch s.DirStrategy {
	case DirDefault, DirOverride, DirWingetLocation, DirJunction, DirNone:
	default:
		return fmt.Errorf("dir_strategy %q is unknown (override, winget-location, junction, none)", s.DirStrategy)
	}
	return nil
}

// Target ist die Kurzform, die im Report und im Plan steht: Paket-ID,
// Store-Produkt-ID, steam://-Link oder Download-URL.
func (s Source) Target() string {
	switch s.Type {
	case SourceWinget:
		return s.Package
	case SourceMSStore:
		return s.ProductID
	case SourceSteam:
		return "steam://install/" + s.AppID
	case SourceURL:
		return s.URL
	default:
		return ""
	}
}
