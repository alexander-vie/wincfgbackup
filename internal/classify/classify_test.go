package classify

import (
	"testing"

	"cfgbackup/internal/model"
)

func TestSkipReason(t *testing.T) {
	skip := []string{
		"Microsoft .NET Runtime - 8.0.34 (x64)",
		"Microsoft Windows Desktop Runtime - 10.0.15 (x64)",
		"Microsoft ASP.NET Core 9.0.0 Shared Framework (x64)",
		"Microsoft .NET Host - 10.0.15 (x64)",
		"Microsoft Visual C++ 2015-2022 Redistributable (x64) - 14.44.35211",
		"Microsoft Visual C++ 2010  x64 Redistributable - 10.0.40219",
		"Microsoft Edge",
		"Microsoft Edge Update",
		"Microsoft Edge WebView2 Runtime",
		"Microsoft Update Health Tools",
		"AV1 Video Extension",
		"AVC Encoder-Videoerweiterung",
		"Deutsch Local Experience Pack",
		"Realtek Audio Driver",
		"NVIDIA Graphics Driver 560.94",
		"Windows-Rechner",
		"Microsoft Store",
		"Microsoft .NET Native Framework Package",
		"Windows App Runtime 1.6",
		"DirectX",
		"Vulkan Run Time Libraries",
		"Microsoft Teams Meeting Add-in for Microsoft Office",
	}
	for _, name := range skip {
		if got := SkipReason(model.App{Name: name}); got == "" {
			t.Errorf("%q sollte ausgelassen werden, wurde aber behalten", name)
		}
	}

	keep := []string{
		"7-Zip 26.06 (x64)",
		"Git",
		"Microsoft .NET SDK 9.0.100 (x64)",
		"Microsoft 365 Apps for enterprise - de-de",
		"Microsoft Visual Studio Code",
		"K-Lite Codec Pack 18.9.0 Full",
		"Notepad++",
		"Adobe Acrobat Reader",
		"Google Chrome",
		"Zoom Workplace",
		"PDF24 Creator 11.35.0",
		"HP Support Assistant",
		"Python 3.12.4 (64-bit)",
		"Java 8 Update 471",
	}
	for _, name := range keep {
		if got := SkipReason(model.App{Name: name}); got != "" {
			t.Errorf("%q wurde als Systembestandteil ausgelassen (%s), ist aber Nutzersoftware", name, got)
		}
	}
}

func TestSkipReasonIsCaseInsensitive(t *testing.T) {
	if got := SkipReason(model.App{Name: "MICROSOFT STORE"}); got == "" {
		t.Error("Großschreibung muss ebenfalls erkannt werden")
	}
}
