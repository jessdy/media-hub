package platforms

import "testing"

func TestDigInt(t *testing.T) {
	raw := map[string]any{
		"data": map[string]any{
			"fans_count":   float64(1200),
			"follow_count": "34",
			"nested":       map[string]any{"posts": float64(7)},
		},
	}
	if got := DigInt(raw, "data.fans_count"); got != 1200 {
		t.Fatalf("fans=%d", got)
	}
	if got := DigInt(raw, "data.missing", "data.follow_count"); got != 34 {
		t.Fatalf("follow=%d", got)
	}
	if got := DigInt(raw, "data.nested.posts"); got != 7 {
		t.Fatalf("posts=%d", got)
	}
}
