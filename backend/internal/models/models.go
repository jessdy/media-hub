package models

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type Platform string

const (
	PlatformXHS       Platform = "xhs"
	PlatformWechatMP  Platform = "wechat_mp"
	PlatformBaijiahao Platform = "baijiahao"
	PlatformToutiao   Platform = "toutiao"
	PlatformX         Platform = "x"
)

var AllPlatforms = []Platform{
	PlatformXHS, PlatformWechatMP, PlatformBaijiahao, PlatformToutiao, PlatformX,
}

type AccountStatus string

const (
	AccountPending  AccountStatus = "pending"
	AccountLoginOK  AccountStatus = "login_ok"
	AccountExpired  AccountStatus = "expired"
	AccountDisabled AccountStatus = "disabled"
)

type Account struct {
	ID              uuid.UUID       `json:"id"`
	Platform        Platform        `json:"platform"`
	DisplayName     string          `json:"display_name"`
	Status          AccountStatus   `json:"status"`
	ObscuraIdentity string          `json:"obscura_identity"`
	FingerprintSeed int64           `json:"fingerprint_seed"`
	StoragePath     string          `json:"storage_path"`
	ProxyURL        *string         `json:"proxy_url,omitempty"`
	Timezone        string          `json:"timezone"`
	Meta            json.RawMessage `json:"meta"`
	LastLoginAt     *time.Time      `json:"last_login_at,omitempty"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
	CDPEndpoint     string          `json:"cdp_endpoint,omitempty"`
}

type AccountCredentials struct {
	AccountID    uuid.UUID       `json:"account_id"`
	AppID        *string         `json:"app_id,omitempty"`
	AppSecret    *string         `json:"app_secret,omitempty"`
	APIKey       *string         `json:"api_key,omitempty"`
	APISecret    *string         `json:"api_secret,omitempty"`
	AccessToken  *string         `json:"access_token,omitempty"`
	RefreshToken *string         `json:"refresh_token,omitempty"`
	Extra        json.RawMessage `json:"extra"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

type PostStatus string

const (
	PostDraft    PostStatus = "draft"
	PostReady    PostStatus = "ready"
	PostArchived PostStatus = "archived"
)

type Post struct {
	ID             uuid.UUID       `json:"id"`
	Title          string          `json:"title"`
	Body           string          `json:"body"`
	CoverPath      *string         `json:"cover_path,omitempty"`
	MediaPaths     json.RawMessage `json:"media_paths"`
	PlatformFields json.RawMessage `json:"platform_fields"`
	Status         PostStatus      `json:"status"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

type TaskStatus string

const (
	TaskPending   TaskStatus = "pending"
	TaskRunning   TaskStatus = "running"
	TaskSuccess   TaskStatus = "success"
	TaskFailed    TaskStatus = "failed"
	TaskCancelled TaskStatus = "cancelled"
)

type PublishTask struct {
	ID          uuid.UUID  `json:"id"`
	PostID      uuid.UUID  `json:"post_id"`
	AccountID   uuid.UUID  `json:"account_id"`
	ScheduledAt time.Time  `json:"scheduled_at"`
	Status      TaskStatus `json:"status"`
	RemoteURL   *string    `json:"remote_url,omitempty"`
	Error       *string    `json:"error,omitempty"`
	StartedAt   *time.Time `json:"started_at,omitempty"`
	FinishedAt  *time.Time `json:"finished_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	// joined
	PostTitle       string   `json:"post_title,omitempty"`
	AccountName     string   `json:"account_name,omitempty"`
	AccountPlatform Platform `json:"account_platform,omitempty"`
}

type MetricsSnapshot struct {
	ID         uuid.UUID       `json:"id"`
	AccountID  uuid.UUID       `json:"account_id"`
	PostID     *uuid.UUID      `json:"post_id,omitempty"`
	MetricDate time.Time       `json:"metric_date"`
	Followers  int64           `json:"followers"`
	Following  int64           `json:"following"`
	Posts      int64           `json:"posts"`
	PostsNew   int64           `json:"posts_new"` // posts published on metric_date
	Views      int64           `json:"views"`     // reads on metric_date when daily; else cumulative
	Likes      int64           `json:"likes"`
	Comments   int64           `json:"comments"`
	Shares     int64           `json:"shares"`
	Raw        json.RawMessage `json:"raw"`
	CreatedAt  time.Time       `json:"created_at"`
}

// AccountStats is the latest basic profile counters shown on the account hub.
type AccountStats struct {
	Followers int64  `json:"followers"`
	Following int64  `json:"following"`
	Posts     int64  `json:"posts"`
	FetchedAt string `json:"fetched_at,omitempty"`
}

type JobStatus string

const (
	JobPending JobStatus = "pending"
	JobRunning JobStatus = "running"
	JobDone    JobStatus = "done"
	JobFailed  JobStatus = "failed"
)

type Job struct {
	ID        uuid.UUID       `json:"id"`
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
	RunAt     time.Time       `json:"run_at"`
	Status    JobStatus       `json:"status"`
	Attempts  int             `json:"attempts"`
	LastError *string         `json:"last_error,omitempty"`
	CreatedAt time.Time       `json:"created_at"`
	UpdatedAt time.Time       `json:"updated_at"`
}
