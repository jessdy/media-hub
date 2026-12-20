package platforms

import (
	"encoding/json"
	"strconv"
	"strings"
)

// DigInt walks a decoded JSON object along dotted paths and returns the first
// number it finds. Paths may use either "a.b.c" or "a.b[0].c" style segments.
func DigInt(raw any, paths ...string) int64 {
	for _, path := range paths {
		if n, ok := digNumber(raw, strings.Split(path, ".")); ok {
			return n
		}
	}
	return 0
}

func digNumber(raw any, parts []string) (int64, bool) {
	if len(parts) == 0 {
		return asInt64(raw)
	}
	key := parts[0]
	rest := parts[1:]
	switch v := raw.(type) {
	case map[string]any:
		child, ok := v[key]
		if !ok {
			return 0, false
		}
		return digNumber(child, rest)
	case []any:
		i, err := strconv.Atoi(strings.Trim(key, "[]"))
		if err != nil || i < 0 || i >= len(v) {
			return 0, false
		}
		return digNumber(v[i], rest)
	default:
		return 0, false
	}
}

func asInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		return int64(n), true
	case float32:
		return int64(n), true
	case int:
		return int64(n), true
	case int64:
		return n, true
	case json.Number:
		i, err := n.Int64()
		return i, err == nil
	case string:
		s := strings.TrimSpace(strings.ReplaceAll(n, ",", ""))
		if s == "" {
			return 0, false
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return 0, false
		}
		return int64(f), true
	default:
		return 0, false
	}
}

// DecodeMap unmarshals JSON into a generic map for DigInt.
func DecodeMap(body []byte) map[string]any {
	var m map[string]any
	_ = json.Unmarshal(body, &m)
	return m
}
