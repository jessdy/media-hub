package login

import "testing"

func TestHeadlessArgs(t *testing.T) {
	if !headlessArgs([]string{"--headless=new"}) {
		t.Fatal("expected headless")
	}
	if headlessArgs([]string{"--window-size=1180,860"}) {
		t.Fatal("did not expect headless")
	}
}

func TestXDoToolKey(t *testing.T) {
	if got := xdotoolKey("Enter"); got != "Return" {
		t.Fatalf("Enter = %s", got)
	}
	if got := xdotoolKey("a"); got != "a" {
		t.Fatalf("a = %s", got)
	}
	if got := xdotoolKey("Shift"); got != "" {
		t.Fatalf("Shift = %s", got)
	}
}
