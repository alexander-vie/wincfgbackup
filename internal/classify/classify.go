// Package classify entscheidet, ob ein Eintrag aus dem Software-Inventar
// Nutzersoftware ist oder ein Systembestandteil, auf den ein Config-Backup
// verzichten kann.
//
// Ein Inventar enthält nicht nur Software, die jemand bewusst installiert hat,
// sondern auch Plattform-Bestandteile: Runtimes, Redistributables, Codec-
// Erweiterungen, Sprachpakete, Treiber und in Windows eingebaute Apps. Diese
// gehören nicht in eine Wiederherstellungsliste — Windows und die Installer
// bringen sie selbst mit.
//
// Die Erkennung ist bewusst konservativ: nur eindeutige Muster, und jedes
// Ergebnis trägt einen Grund für den Report. Was nicht sicher zuzuordnen ist,
// bleibt Nutzersoftware und wird gelistet — nicht stillschweigend verworfen.
package classify

import (
	"regexp"
	"strings"

	"cfgbackup/internal/model"
)

// rule ist eine Erkennung: passt der Name, wird der Eintrag ausgelassen und der
// Grund wandert unverändert in den Report.
type rule struct {
	re     *regexp.Regexp
	reason string
}

// Die Reihenfolge ist die Prüfreihenfolge; der erste Treffer gewinnt.
var rules = []rule{
	// .NET-Runtimes und -Hosts. Das SDK ist bewusst NICHT dabei: es ist ein
	// eigenständig installiertes Entwicklerwerkzeug, kein mitgelieferter Runtime.
	{regexp.MustCompile(`(?i)^microsoft \.net (runtime|desktop runtime|asp\.net core|host|hosting bundle|targeting pack|template engine|native (framework|runtime) package)\b`), ".NET Runtime (system component)"},
	{regexp.MustCompile(`(?i)^microsoft windows desktop runtime\b`), ".NET Desktop Runtime (system component)"},
	{regexp.MustCompile(`(?i)^microsoft asp\.net core\b`), "ASP.NET Core Runtime (system component)"},
	{regexp.MustCompile(`(?i)^windows desktop runtime\b`), ".NET Desktop Runtime (system component)"},

	// C++-Redistributables und UI-Frameworks.
	{regexp.MustCompile(`(?i)^microsoft visual c\+\+.*(redistributable|runtime)`), "Visual C++ Redistributable (system component)"},
	{regexp.MustCompile(`(?i)^microsoft\.ui\.xaml\b`), "UI framework (system component)"},
	{regexp.MustCompile(`(?i)^(winappruntime|windows app runtime)\b`), "Windows App Runtime (system component)"},

	// Browser-Engines, die als Systemkomponente mitlaufen.
	{regexp.MustCompile(`(?i)^microsoft edge( update)?$`), "Microsoft Edge (system component)"},
	{regexp.MustCompile(`(?i)^microsoft edge webview2 runtime\b`), "WebView2 Runtime (system component)"},
	{regexp.MustCompile(`(?i)^microsoft update health tools\b`), "Windows Update tool (system component)"},

	// Grafik-/Audio-Laufzeitbibliotheken.
	{regexp.MustCompile(`(?i)^directx\b`), "DirectX (system component)"},
	{regexp.MustCompile(`(?i)^vulkan run ?time\b`), "Vulkan Runtime (system component)"},
	{regexp.MustCompile(`(?i)^nvidia physx\b`), "PhysX (system component)"},
	{regexp.MustCompile(`(?i)^openal\b`), "OpenAL (system component)"},

	// Treiberpakete, die über ARP auftauchen.
	{regexp.MustCompile(`(?i)^realtek .*driver\b`), "Driver (system component)"},
	{regexp.MustCompile(`(?i)^nvidia (graphics )?driver\b`), "Driver (system component)"},
	{regexp.MustCompile(`(?i)^amd (chipset|graphics) driver\b`), "Driver (system component)"},
	{regexp.MustCompile(`(?i)^intel\(r\) .*driver\b`), "Driver (system component)"},

	// Weitere Windows-Bestandteile.
	{regexp.MustCompile(`(?i)^microsoft engagement framework\b`), "Windows Engagement Framework (system component)"},
	{regexp.MustCompile(`(?i)^widgets platform runtime\b`), "Windows Widgets Runtime (system component)"},
	{regexp.MustCompile(`(?i)^windows web experience pack\b`), "Windows Web Experience Pack (system component)"},
	{regexp.MustCompile(`(?i)^start experiences-app\b`), "Windows Start experience (system component)"},
	{regexp.MustCompile(`(?i)^windows package manager source\b`), "Package source configuration (system component)"},
	{regexp.MustCompile(`(?i)^windows advanced settings\b`), "Windows component (system component)"},
	{regexp.MustCompile(`(?i)windows-anwendungskompatibilit`), "Windows compatibility database (system component)"},
	{regexp.MustCompile(`(?i)^host der store-benutzeroberfl`), "Store UI (system component)"},
	{regexp.MustCompile(`(?i)^xbox identity provider\b`), "Xbox identity (system component)"},
	{regexp.MustCompile(`(?i)^mixed reality-portal\b`), "Mixed Reality portal (system component)"},
	{regexp.MustCompile(`(?i)^diagnostic data viewer\b`), "Diagnostic tool (system component)"},
	{regexp.MustCompile(`(?i)^feedback-hub\b`), "Feedback Hub (system component)"},
	{regexp.MustCompile(`(?i)^hilfe anfordern\b`), "Windows Help (system component)"},
	{regexp.MustCompile(`(?i)^game bar\b`), "Game Bar (system component)"},
	{regexp.MustCompile(`(?i)^microsoft edge für game bar\b`), "Game Bar overlay (system component)"},
	{regexp.MustCompile(`(?i)meeting add-in\b`), "Office/Teams add-in (system component)"},

	// Sprach- und Erfahrungspakete.
	{regexp.MustCompile(`(?i)(local experience pack|language pack|sprachpaket)`), "Language pack (system component)"},
}

// builtinApps sind in Windows eingebaute Apps (deutsche und englische Namen).
// Sie kommen mit jedem Windows und werden vom Store/Konto wiederhergestellt.
// Echte Fremdsoftware aus dem Store (WhatsApp, Adobe, To Do, …) steht bewusst
// NICHT hier.
var builtinApps = map[string]string{
	"microsoft store":          "Microsoft Store (system component)",
	"store":                    "Microsoft Store (system component)",
	"windows-rechner":          "Windows Calculator (system component)",
	"calculator":               "Calculator (system component)",
	"windows-uhr":              "Windows Clock (system component)",
	"clock":                    "Clock (system component)",
	"windows-kamera":           "Windows Camera (system component)",
	"camera":                   "Camera (system component)",
	"windows-karten":           "Windows Maps (system component)",
	"maps":                     "Maps (system component)",
	"windows-editor":           "Windows Notepad (system component)",
	"windows-audiorekorder":    "Windows Sound Recorder (system component)",
	"sound recorder":           "Sound Recorder (system component)",
	"windows medienwiedergabe": "Windows Media Player (system component)",
	"media player":             "Media Player (system component)",
	"windows-sicherheit":       "Windows Security (system component)",
	"windows security":         "Windows Security (system component)",
	"microsoft fotos":          "Photos (system component)",
	"fotos":                    "Photos (system component)",
	"photos":                   "Photos (system component)",
	"paint":                    "Paint (system component)",
	"snipping tool":            "Snipping Tool (system component)",
	"microsoft kontakte":       "Contacts (system component)",
	"people":                   "Contacts (system component)",
	"mail und kalender":        "Mail and Calendar (system component)",
	"mail and calendar":        "Mail and Calendar (system component)",
	"nachrichten":              "News (system component)",
	"news":                     "News (system component)",
	"msn wetter":               "MSN Weather (system component)",
	"msn weather":              "MSN Weather (system component)",
	"microsoft bing":           "Bing (system component)",
	"mobile geräte":            "Mobile Devices (system component)",
	"mobile devices":           "Mobile Devices (system component)",
	"smartphone-link":          "Phone Link (system component)",
	"phone link":               "Phone Link (system component)",
	"microsoft-remotedesktop":  "Remote Desktop (system component)",
	"remote desktop":           "Remote Desktop (system component)",
	"microsoft-kurznotizen":    "Sticky Notes (system component)",
	"sticky notes":             "Sticky Notes (system component)",
}

// codecTokens sind die Kürzel der Microsoft-Media-Erweiterungen. Zusammen mit
// einem Erweiterungs-Marker (Extension/Erweiterung) ergeben sie einen Treffer.
// "Codec Pack" (z. B. K-Lite) ist bewusst KEIN Treffer — das ist Software.
var codecTokens = []string{"av1", "avc", "hevc", "heif", "jpeg xl", "mpeg-2", "vp9", "webp", "webmedia", "webmedien", "raw"}

var reExtensionMarker = regexp.MustCompile(`(?i)(extension|erweiterung)`)

// SkipReason prüft, ob ein Programm ein Windows-Systembestandteil ist, und
// liefert den Grund für den Report. Nutzersoftware liefert "".
func SkipReason(app model.App) string {
	name := strings.TrimSpace(app.Name)
	if name == "" {
		return ""
	}
	for _, r := range rules {
		if r.re.MatchString(name) {
			return r.reason
		}
	}
	if reason, ok := builtinApps[strings.ToLower(name)]; ok {
		return reason
	}
	if reExtensionMarker.MatchString(name) && hasCodecToken(name) {
		return "Media/codec extension (system component)"
	}
	return ""
}

func hasCodecToken(name string) bool {
	lower := strings.ToLower(name)
	for _, tok := range codecTokens {
		if strings.Contains(lower, tok) {
			return true
		}
	}
	return false
}
