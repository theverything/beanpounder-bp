package skill

import (
	"strings"
	"testing"
)

func TestContentEmbedded(t *testing.T) {
	if len(Content) == 0 {
		t.Fatal("SKILL.md content is empty")
	}
	s := string(Content)
	for _, marker := range []string{
		"name: brew-profiles",
		"bp validate",
		"bp skill",
		"milliseconds",
		"3967",
	} {
		if !strings.Contains(s, marker) {
			t.Errorf("SKILL.md missing marker %q", marker)
		}
	}
}
