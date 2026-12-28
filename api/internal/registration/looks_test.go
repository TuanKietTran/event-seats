package registration

import (
	"os"
	"strings"
	"testing"
)

// The web app lists the same parts; one that only the server knows would save
// and then show nothing.
func TestLookPartsMatchTheWebApp(t *testing.T) {
	src, err := os.ReadFile("../../../web/src/look/look.ts")
	if err != nil {
		t.Skipf("web sources not here: %v", err)
	}
	_, parts, _ := strings.Cut(string(src), "export const PARTS = {")
	parts, _, _ = strings.Cut(parts, "} as const")
	for _, part := range lookParts {
		_, list, found := strings.Cut(parts, "\n  "+part.name+": {")
		if !found {
			t.Errorf("the web app has no part %q", part.name)
			continue
		}
		list, _, _ = strings.Cut(list, "}")
		if got := strings.Count(list, `: "`); got != len(part.allowed) {
			t.Errorf("%s: the web app has %d variants, the server %d", part.name, got, len(part.allowed))
		}
		for _, v := range part.allowed {
			if !strings.Contains(list, v+`: "`) {
				t.Errorf("%s: the web app does not know %q", part.name, v)
			}
		}
	}
}

func TestBuiltinLooksAreValid(t *testing.T) {
	seen := map[string]bool{}
	for _, l := range BuiltinLooks() {
		if seen[l.Key] {
			t.Errorf("two looks are called %q", l.Key)
		}
		seen[l.Key] = true
		l.Key = "copy-of-" + l.Key
		if _, err := validateLook(l); err != nil {
			t.Errorf("%s: %v", l.Name, err)
		}
	}
}
