package login

import (
	"runtime"
	"testing"
)

func TestAgentBrowserKey(t *testing.T) {
	if got := agentBrowserKey("Enter"); got != "Enter" {
		t.Fatalf("Enter = %s", got)
	}
	if got := agentBrowserKey(" "); got != "Space" {
		t.Fatalf("space = %s", got)
	}
	if got := agentBrowserKey("Shift"); got != "" {
		t.Fatalf("Shift = %s", got)
	}
}

func TestUseAgentBrowserLoginOffLinux(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("linux may use agent-browser when the service has no display")
	}
	if useAgentBrowserLogin() {
		t.Fatal("agent-browser login is only for a displayless Linux host")
	}
}
