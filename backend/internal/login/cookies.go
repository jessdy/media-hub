package login

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// chromeCookie is a cookie as returned by CDP Storage.getCookies.
type chromeCookie struct {
	Name     string  `json:"name"`
	Value    string  `json:"value"`
	Domain   string  `json:"domain"`
	Path     string  `json:"path"`
	Expires  float64 `json:"expires"`
	HTTPOnly bool    `json:"httpOnly"`
	Secure   bool    `json:"secure"`
	Session  bool    `json:"session"`
	SameSite string  `json:"sameSite"`
}

// obscuraCookie is one entry of an Obscura identity's storage/cookies.json.
type obscuraCookie struct {
	Name     string `json:"name"`
	Value    string `json:"value"`
	Domain   string `json:"domain"`
	Path     string `json:"path"`
	Secure   bool   `json:"secure"`
	HTTPOnly bool   `json:"httpOnly"`
	SameSite string `json:"sameSite"`
	Expires  *int64 `json:"expires"`
	HostOnly bool   `json:"hostOnly"`
}

func toObscura(cookies []chromeCookie) []obscuraCookie {
	out := make([]obscuraCookie, 0, len(cookies))
	for _, c := range cookies {
		oc := obscuraCookie{
			Name:     c.Name,
			Value:    c.Value,
			Domain:   strings.TrimPrefix(c.Domain, "."),
			Path:     c.Path,
			Secure:   c.Secure,
			HTTPOnly: c.HTTPOnly,
			SameSite: c.SameSite,
			// Chrome marks domain cookies with a leading dot.
			HostOnly: !strings.HasPrefix(c.Domain, "."),
		}
		if oc.SameSite == "" {
			oc.SameSite = "Lax" // what browsers assume when the attribute is absent
		}
		if !c.Session && c.Expires > 0 {
			exp := int64(c.Expires)
			oc.Expires = &exp
		}
		out = append(out, oc)
	}
	return out
}

// writeJar replaces the identity's cookie jar atomically.
func writeJar(storagePath string, cookies []obscuraCookie) error {
	if err := os.MkdirAll(storagePath, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cookies, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(storagePath, "cookies-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(storagePath, "cookies.json"))
}
