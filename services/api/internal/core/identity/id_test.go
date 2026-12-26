package identity

import (
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	id := New()
	if got, err := Parse(id.String()); err != nil || got != id {
		t.Fatalf("Parse(%s) = %s, %v", id, got, err)
	}
	for _, s := range []string{"", "1", strings.ToLower(id.String()), id.String() + "0",
		"8ZZZZZZZZZZZZZZZZZZZZZZZZZ", "01JQ8Y7K4M2N6P9R3T5V8W0XYU", "01JQ8Y7K4M2N6P9R3T5V8W0XY'"} {
		if _, err := Parse(s); err == nil {
			t.Errorf("Parse(%q) deveria falhar", s)
		}
	}
}
