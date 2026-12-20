package config

import "testing"

func TestValidateDSHDisabled(t *testing.T) {
	c := &Config{DSHEnabled: false}
	if err := c.ValidateDSH(); err != nil {
		t.Fatal(err)
	}
}

func TestValidateDSHRequiresPublicURL(t *testing.T) {
	c := &Config{DSHEnabled: true, DSHPort: "13080", DSHHome: "/tmp/dsh", DSHPublicURL: ""}
	if err := c.ValidateDSH(); err == nil {
		t.Fatal("expected public url check")
	}
}
