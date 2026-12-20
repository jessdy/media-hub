package platforms

import (
	"encoding/json"
	"time"

	"media-hub/internal/models"
)

// MergeAccountStats writes the latest profile counters into account.meta.stats.
func MergeAccountStats(raw json.RawMessage, res *MetricsResult) json.RawMessage {
	meta := map[string]any{}
	_ = json.Unmarshal(raw, &meta)
	meta["stats"] = models.AccountStats{
		Followers: res.Followers,
		Following: res.Following,
		Posts:     res.Posts,
		FetchedAt: time.Now().UTC().Format(time.RFC3339),
	}
	out, err := json.Marshal(meta)
	if err != nil {
		return raw
	}
	return out
}

// StatsFromMeta reads the denormalized counters for the account hub.
func StatsFromMeta(raw json.RawMessage) *models.AccountStats {
	var wrap struct {
		Stats *models.AccountStats `json:"stats"`
	}
	if json.Unmarshal(raw, &wrap) != nil || wrap.Stats == nil {
		return nil
	}
	return wrap.Stats
}
