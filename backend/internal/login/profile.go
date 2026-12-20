package login

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

// Profile is what a platform reports about the account that just logged in.
type Profile struct {
	Name   string `json:"name"`
	ID     string `json:"id"`
	Avatar string `json:"avatar"`
}

// merge fills the fields that are still empty; earlier sources win.
func (p *Profile) merge(o Profile) {
	if p.Name == "" {
		p.Name = clean(o.Name)
	}
	if p.ID == "" {
		p.ID = clean(o.ID)
	}
	if p.Avatar == "" {
		p.Avatar = strings.TrimSpace(o.Avatar)
	}
}

func clean(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 80 {
		s = string(r[:80])
	}
	return s
}

// Rule extracts a Profile from one of the platform's own responses.
type Rule struct {
	// Match is a substring of the response URL this rule applies to.
	Match string
	// Probe is a same-origin URL the logged-in page can fetch to get the same
	// payload, used when the page did not request it by itself.
	Probe string
	// JSON dot paths ("data.user.name", "users.0.name"); the first non-empty wins.
	Name, ID, Avatar []string
	// IDPrefix is prepended to an ID found through the ID paths (e.g. "@").
	IDPrefix string
	// NameRe, IDRe and AvatarRe handle non-JSON bodies such as HTML; group 1 is the value.
	NameRe, IDRe, AvatarRe *regexp.Regexp
}

func (r Rule) parse(body []byte) Profile {
	var p Profile
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber() // numeric user ids exceed float64 precision
	var doc any
	if err := dec.Decode(&doc); err == nil {
		p.Name = firstPath(doc, r.Name)
		p.Avatar = firstPath(doc, r.Avatar)
		if id := firstPath(doc, r.ID); id != "" {
			p.ID = r.IDPrefix + id
		}
	}
	if p.Name == "" && r.NameRe != nil {
		p.Name = firstGroup(r.NameRe, body)
	}
	if p.ID == "" && r.IDRe != nil {
		p.ID = firstGroup(r.IDRe, body)
	}
	if p.Avatar == "" && r.AvatarRe != nil {
		p.Avatar = strings.TrimSpace(firstGroup(r.AvatarRe, body))
	}
	return p
}

func firstGroup(re *regexp.Regexp, body []byte) string {
	if m := re.FindSubmatch(body); len(m) > 1 {
		return string(m[1])
	}
	return ""
}

func firstPath(doc any, paths []string) string {
	for _, path := range paths {
		if v := lookup(doc, path); v != "" {
			return v
		}
	}
	return ""
}

// lookup walks a dot path through decoded JSON and returns scalar leaves as text.
func lookup(doc any, path string) string {
	cur := doc
	for _, key := range strings.Split(path, ".") {
		switch node := cur.(type) {
		case map[string]any:
			cur = node[key]
		case []any:
			i, err := strconv.Atoi(key)
			if err != nil || i < 0 || i >= len(node) {
				return ""
			}
			cur = node[i]
		default:
			return ""
		}
	}
	switch v := cur.(type) {
	case string:
		return strings.TrimSpace(v)
	case json.Number:
		if s := v.String(); s != "0" {
			return s
		}
	}
	return ""
}
