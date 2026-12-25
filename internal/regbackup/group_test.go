package regbackup

import (
	"testing"

	"cfgbackup/internal/model"
)

func TestIsSystemVendor(t *testing.T) {
	for _, n := range []string{"Microsoft", "microsoft", "Classes", "Policies", "Wow6432Node", "ODBC"} {
		if !IsSystemVendor(n) {
			t.Errorf("%q sollte als Systemzweig gelten", n)
		}
	}
	for _, n := range []string{"Google", "7-Zip", "Valve", "NCH Software", "Adobe"} {
		if IsSystemVendor(n) {
			t.Errorf("%q ist Nutzerkonfiguration und darf nicht ausgeschlossen werden", n)
		}
	}
}

func TestSafeFileName(t *testing.T) {
	cases := []struct{ in, want string }{
		{"7-Zip", "7-Zip"},
		{"Bird's Eye Games", "Bird's Eye Games"},
		{"Cisco Systems, Inc.", "Cisco Systems, Inc"},
		{"a/b:c*d?e", "a_b_c_d_e"},
		{"  .Rand.  ", "Rand"},
		{"", "unnamed"},
		{"CON", "_CON"},
		{"con", "_con"},
	}
	for _, c := range cases {
		if got := SafeFileName(c.in); got != c.want {
			t.Errorf("SafeFileName(%q) = %q, erwartet %q", c.in, got, c.want)
		}
	}
}

func TestFileNamesResolvesCollisions(t *testing.T) {
	got := FileNames([]string{"Adobe", "adobe", "Adobe!"})
	want := map[string]string{"Adobe": "Adobe", "adobe": "adobe-2", "Adobe!": "Adobe!"}
	for in, exp := range want {
		if got[in] != exp {
			t.Errorf("FileNames(%q) = %q, erwartet %q (alle: %v)", in, got[in], exp, got)
		}
	}
}

func TestMatchApps(t *testing.T) {
	apps := []model.App{
		{Name: "Google Chrome", Publisher: "Google LLC"},
		{Name: "Adobe Acrobat Reader", Publisher: "Adobe"},
		{Name: "NCH Software Debut", Publisher: "NCH Software"},
		{Name: "7-Zip 26.06 (x64)", Publisher: "Igor Pavlov"},
		{Name: "Detroit: Become Human", Publisher: "Quantic Dream"},
		{Name: "Zoom Workplace", Publisher: "Zoom Video Communications"},
		{Name: "Game Bar", Publisher: "Microsoft Corporation"},
	}
	cases := []struct {
		vendor string
		want   []string
	}{
		{"Google", []string{"Google Chrome"}},
		{"Adobe", []string{"Adobe Acrobat Reader"}},
		{"NCH Software", []string{"NCH Software Debut"}},
		{"7-Zip", []string{"7-Zip 26.06 (x64)"}},
		{"4A-Games", nil},
		{"Valve", nil},
	}
	for _, c := range cases {
		got := MatchApps(c.vendor, apps)
		if len(got) != len(c.want) {
			t.Errorf("MatchApps(%q) = %v, erwartet %v", c.vendor, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("MatchApps(%q) = %v, erwartet %v", c.vendor, got, c.want)
			}
		}
	}
}

func TestIsGUIDName(t *testing.T) {
	if !IsGUIDName("7d96caee-06e6-597c-9f2f-c7bb2e0948b4") {
		t.Error("GUID sollte erkannt werden")
	}
	if IsGUIDName("4A-Games") || IsGUIDName("Google") {
		t.Error("echte Herstellernamen sind keine GUIDs")
	}
}
