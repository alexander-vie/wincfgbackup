//go:build windows

package capture

import (
	"regexp"
	"strings"

	"golang.org/x/sys/windows/registry"

	"cfgbackup/internal/model"
)

// uninstallPath ist der ARP-Zweig, in dem Installer ihre Programme eintragen.
const uninstallPath = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`

// reNoise filtert KB-Patches und Windows-Updates heraus, die als ARP-Einträge
// auftauchen, aber kein Programm sind.
var reNoise = regexp.MustCompile(`^(KB\d+|Update for |Security Update|Hotfix)`)

// arpView ist eine Sicht auf die Uninstall-Keys: Hive, Registry-View und das
// Präfix im Feld Id (HKLM64, HKLM32, HKCU).
type arpView struct {
	hive  registry.Key
	label string
	view  uint32
}

// readARP liest alle Uninstall-Einträge aus den drei Sichten. Jeder Eintrag wird
// zu einem model.App; die ARP-Kennung landet in WingetID mit "ARP\"-Präfix, damit
// HasWingetID() sie korrekt als "keine echte winget-ID" behandelt.
func readARP() ([]model.App, error) {
	views := []arpView{
		{hive: registry.LOCAL_MACHINE, label: "HKLM64", view: registry.WOW64_64KEY},
		{hive: registry.LOCAL_MACHINE, label: "HKLM32", view: registry.WOW64_32KEY},
		{hive: registry.CURRENT_USER, label: "HKCU", view: registry.WOW64_64KEY},
	}

	var apps []model.App
	var firstErr error
	okCount := 0

	for _, v := range views {
		got, err := readARPView(v)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		okCount++
		apps = append(apps, got...)
	}

	// Nur wenn keine der drei Sichten lesbar war, ist das ein Fehler. Eine leere
	// Sicht (z. B. HKCU ohne Einträge) ist normal.
	if okCount == 0 {
		return nil, firstErr
	}
	return apps, nil
}

// readARPView liest einen Zweig einer Sicht.
func readARPView(v arpView) ([]model.App, error) {
	root, err := registry.OpenKey(v.hive, uninstallPath, registry.READ|v.view)
	if err != nil {
		return nil, err
	}
	defer root.Close()

	names, err := root.ReadSubKeyNames(-1)
	if err != nil {
		return nil, err
	}

	var apps []model.App
	for _, sub := range names {
		app, ok := readUninstallKey(root, v, sub)
		if ok {
			apps = append(apps, app)
		}
	}
	return apps, nil
}

// readUninstallKey liest einen einzelnen Uninstall-Key und filtert, was kein
// Programm ist: Systemkomponenten, Patches und Treiber-Updates.
func readUninstallKey(root registry.Key, v arpView, sub string) (model.App, bool) {
	k, err := registry.OpenKey(root, sub, registry.READ|v.view)
	if err != nil {
		return model.App{}, false
	}
	defer k.Close()

	display := strings.TrimSpace(getString(k, "DisplayName"))
	if display == "" {
		return model.App{}, false
	}
	// Systemkomponenten und Kind-Einträge (z. B. Update-Pakete) sind keine
	// Software, die man migriert.
	if getInt(k, "SystemComponent") == 1 {
		return model.App{}, false
	}
	if getString(k, "ParentKeyName") != "" {
		return model.App{}, false
	}
	switch strings.ToLower(getString(k, "ReleaseType")) {
	case "update", "hotfix", "security update":
		return model.App{}, false
	}
	if reNoise.MatchString(display) {
		return model.App{}, false
	}

	app := model.App{
		Name:        display,
		Version:     strings.TrimSpace(getString(k, "DisplayVersion")),
		Publisher:   strings.TrimSpace(getString(k, "Publisher")),
		InstallRoot: strings.TrimSpace(getString(k, "InstallLocation")),
		URL:         strings.TrimSpace(getString(k, "URLInfoAbout")),
		WingetID:    `ARP\` + v.label + `\` + sub,
		RegistryKey: v.label + `\` + uninstallPath + `\` + sub,
	}
	return app, true
}

// getString liest einen Zeichenkettenwert; fehlt er oder hat er einen anderen
// Typ, gilt er als leer.
func getString(k registry.Key, name string) string {
	s, _, err := k.GetStringValue(name)
	if err != nil {
		return ""
	}
	return s
}

// getInt liest einen DWORD-Wert; fehlt er, gilt 0.
func getInt(k registry.Key, name string) uint64 {
	n, _, err := k.GetIntegerValue(name)
	if err != nil {
		return 0
	}
	return n
}
