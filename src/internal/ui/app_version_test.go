package ui

import (
	"strings"
	"testing"
)

func TestAppVersion(t *testing.T) {
	old := BuildVersion
	t.Cleanup(func() { BuildVersion = old })

	cases := []struct {
		name     string
		embedded string
		want     string
	}{
		{name: "injected", embedded: "9.8.7", want: "9.8.7"},
		{name: "fallback", embedded: "", want: "сборка без версии"},
		{name: "whitespace", embedded: "   ", want: "сборка без версии"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			BuildVersion = tc.embedded
			if got := appVersion(); got != tc.want {
				t.Errorf("appVersion() = %q, want %q", got, tc.want)
			}
			if got := (&App{}).AppVersion(); got != tc.want {
				t.Errorf("AppVersion() = %q, want %q", got, tc.want)
			}
			summary := buildSummary()
			if !strings.Contains(summary, "версия: "+tc.want) {
				t.Errorf("buildSummary() = %q, want version %q", summary, tc.want)
			}
			if tc.want == "сборка без версии" &&
				(strings.Contains(summary, "(devel)") || strings.Contains(summary, "unknown")) {
				t.Errorf("buildSummary() must not expose technical versions, got %q", summary)
			}
		})
	}
}
