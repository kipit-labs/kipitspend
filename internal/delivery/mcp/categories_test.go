package mcp

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The icons an agent may pick are those the app draws.
func TestIconsAreTheApps(t *testing.T) {
	src, err := os.ReadFile("../../../web/src/lib/icons.ts")
	if err != nil {
		t.Fatal(err)
	}
	_, list, _ := strings.Cut(string(src), "categoryIcons: Record<string, LucideIcon> = {")
	list, _, _ = strings.Cut(list, "};")
	var want []string
	for _, m := range regexp.MustCompile(`(?m)^  "?([a-z0-9-]+)"?: `).FindAllStringSubmatch(list, -1) {
		want = append(want, m[1])
	}
	if len(want) == 0 || !slices.Equal(icons, want) {
		t.Errorf("icons %v, the app's %v", icons, want)
	}
}
