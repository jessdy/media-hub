package platforms

import (
	"context"

	"media-hub/internal/models"
)

type PublishInput struct {
	Account *models.Account
	Post    *models.Post
	Creds   *models.AccountCredentials
	CDPURL  string // Obscura CDP HTTP endpoint when browser session is running
}

type PublishResult struct {
	RemoteURL string
	Raw       map[string]any
}

type MetricsInput struct {
	Account *models.Account
	Post    *models.Post // optional
	Creds   *models.AccountCredentials
	CDPURL  string
}

type MetricsResult struct {
	Followers int64
	Following int64
	Posts     int64
	PostsNew  int64 // posts published today (metric day); 0 if unknown
	Views     int64 // prefer daily reads for today; else cumulative total
	Likes     int64
	Comments  int64
	Shares    int64
	Raw       map[string]any
	// Daily optional per-day activity to backfill (YYYY-MM-DD local).
	Daily []DayActivity
}

// DayActivity is posts published / reads for one calendar day.
type DayActivity struct {
	Date     string
	PostsNew int64
	Views    int64
	HasPosts bool
	HasViews bool
}

type LoginInfo struct {
	LoginURL    string `json:"login_url"`
	CDPEndpoint string `json:"cdp_endpoint,omitempty"`
	Hint        string `json:"hint"`
}

type Adapter interface {
	Platform() models.Platform
	OpenLogin(ctx context.Context, account *models.Account, cdpURL string) (*LoginInfo, error)
	LoginCheck(ctx context.Context, account *models.Account, creds *models.AccountCredentials, cdpURL string) (bool, error)
	Publish(ctx context.Context, in PublishInput) (*PublishResult, error)
	FetchMetrics(ctx context.Context, in MetricsInput) (*MetricsResult, error)
}

type Registry struct {
	by map[models.Platform]Adapter
}

func NewRegistry(adapters ...Adapter) *Registry {
	r := &Registry{by: make(map[models.Platform]Adapter)}
	for _, a := range adapters {
		r.by[a.Platform()] = a
	}
	return r
}

func (r *Registry) Get(p models.Platform) (Adapter, bool) {
	a, ok := r.by[p]
	return a, ok
}

func (r *Registry) All() []Adapter {
	out := make([]Adapter, 0, len(r.by))
	for _, a := range r.by {
		out = append(out, a)
	}
	return out
}
