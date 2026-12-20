package db

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"media-hub/internal/models"
	"media-hub/internal/notify"
)

type Store struct {
	Pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store { return &Store{Pool: pool} }

func (s *Store) CreateAccount(ctx context.Context, a *models.Account) error {
	if a.Meta == nil {
		a.Meta = json.RawMessage(`{}`)
	}
	return s.Pool.QueryRow(ctx, `
		INSERT INTO accounts (platform, display_name, status, obscura_identity, fingerprint_seed, storage_path, proxy_url, timezone, meta)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		RETURNING id, created_at, updated_at`,
		a.Platform, a.DisplayName, a.Status, a.ObscuraIdentity, a.FingerprintSeed, a.StoragePath, a.ProxyURL, a.Timezone, a.Meta,
	).Scan(&a.ID, &a.CreatedAt, &a.UpdatedAt)
}

func (s *Store) ListAccounts(ctx context.Context, platform string) ([]models.Account, error) {
	q := `SELECT id, platform, display_name, status, obscura_identity, fingerprint_seed, storage_path, proxy_url, COALESCE(timezone,'Asia/Shanghai'), meta, last_login_at, created_at, updated_at FROM accounts`
	args := []any{}
	if platform != "" {
		q += ` WHERE platform = $1`
		args = append(args, platform)
	}
	q += ` ORDER BY created_at DESC`
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Account
	for rows.Next() {
		var a models.Account
		if err := rows.Scan(&a.ID, &a.Platform, &a.DisplayName, &a.Status, &a.ObscuraIdentity, &a.FingerprintSeed, &a.StoragePath, &a.ProxyURL, &a.Timezone, &a.Meta, &a.LastLoginAt, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) GetAccount(ctx context.Context, id uuid.UUID) (*models.Account, error) {
	var a models.Account
	err := s.Pool.QueryRow(ctx, `
		SELECT id, platform, display_name, status, obscura_identity, fingerprint_seed, storage_path, proxy_url, COALESCE(timezone,'Asia/Shanghai'), meta, last_login_at, created_at, updated_at
		FROM accounts WHERE id=$1`, id).
		Scan(&a.ID, &a.Platform, &a.DisplayName, &a.Status, &a.ObscuraIdentity, &a.FingerprintSeed, &a.StoragePath, &a.ProxyURL, &a.Timezone, &a.Meta, &a.LastLoginAt, &a.CreatedAt, &a.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// FindAccountByPlatformUID returns another account logged into the same
// platform account, or nil when there is none.
func (s *Store) FindAccountByPlatformUID(ctx context.Context, platform models.Platform, uid string, exclude uuid.UUID) (*models.Account, error) {
	var a models.Account
	err := s.Pool.QueryRow(ctx, `
		SELECT id, platform, display_name, status
		FROM accounts
		WHERE platform=$1 AND meta->>'platform_uid'=$2 AND id<>$3
		ORDER BY created_at ASC LIMIT 1`, platform, uid, exclude).
		Scan(&a.ID, &a.Platform, &a.DisplayName, &a.Status)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (s *Store) UpdateAccount(ctx context.Context, a *models.Account) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE accounts SET display_name=$2, status=$3, proxy_url=$4, timezone=$5, meta=$6, last_login_at=$7, updated_at=now()
		WHERE id=$1`, a.ID, a.DisplayName, a.Status, a.ProxyURL, a.Timezone, a.Meta, a.LastLoginAt)
	return err
}

func (s *Store) DeleteAccount(ctx context.Context, id uuid.UUID) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// Historical AI tables reference ai_accounts without ON DELETE CASCADE.
	// Clean that account's leftover rows first so deleting the account can
	// cascade through ai_accounts. Keep the tables themselves.
	for _, q := range []string{
		`DELETE FROM ai_drafts WHERE account_id=$1`,
		`DELETE FROM ai_memories WHERE account_id=$1`,
		`DELETE FROM ai_approvals WHERE run_id IN (SELECT id FROM ai_runs WHERE account_id=$1)`,
		`DELETE FROM ai_usage WHERE run_id IN (SELECT id FROM ai_runs WHERE account_id=$1)`,
		`DELETE FROM ai_artifacts WHERE run_id IN (SELECT id FROM ai_runs WHERE account_id=$1)`,
		`DELETE FROM ai_steps WHERE run_id IN (SELECT id FROM ai_runs WHERE account_id=$1)`,
		`DELETE FROM ai_events WHERE run_id IN (SELECT id FROM ai_runs WHERE account_id=$1)`,
		`DELETE FROM ai_runs WHERE account_id=$1`,
		`DELETE FROM ai_sessions WHERE account_id=$1`,
		`DELETE FROM ai_materials WHERE account_id=$1`,
		`DELETE FROM ai_accounts WHERE id=$1`,
		`DELETE FROM accounts WHERE id=$1`,
	} {
		if _, err := tx.Exec(ctx, q, id); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *Store) UpsertCredentials(ctx context.Context, c *models.AccountCredentials) error {
	if c.Extra == nil {
		c.Extra = json.RawMessage(`{}`)
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO account_credentials (account_id, app_id, app_secret, api_key, api_secret, access_token, refresh_token, extra, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,now())
		ON CONFLICT (account_id) DO UPDATE SET
			app_id=EXCLUDED.app_id, app_secret=EXCLUDED.app_secret, api_key=EXCLUDED.api_key, api_secret=EXCLUDED.api_secret,
			access_token=EXCLUDED.access_token, refresh_token=EXCLUDED.refresh_token, extra=EXCLUDED.extra, updated_at=now()`,
		c.AccountID, c.AppID, c.AppSecret, c.APIKey, c.APISecret, c.AccessToken, c.RefreshToken, c.Extra)
	return err
}

func (s *Store) GetCredentials(ctx context.Context, accountID uuid.UUID) (*models.AccountCredentials, error) {
	var c models.AccountCredentials
	err := s.Pool.QueryRow(ctx, `
		SELECT account_id, app_id, app_secret, api_key, api_secret, access_token, refresh_token, extra, updated_at
		FROM account_credentials WHERE account_id=$1`, accountID).
		Scan(&c.AccountID, &c.AppID, &c.AppSecret, &c.APIKey, &c.APISecret, &c.AccessToken, &c.RefreshToken, &c.Extra, &c.UpdatedAt)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (s *Store) CreatePost(ctx context.Context, p *models.Post) error {
	if p.MediaPaths == nil {
		p.MediaPaths = json.RawMessage(`[]`)
	}
	if p.PlatformFields == nil {
		p.PlatformFields = json.RawMessage(`{}`)
	}
	return s.Pool.QueryRow(ctx, `
		INSERT INTO posts (title, body, cover_path, media_paths, platform_fields, status)
		VALUES ($1,$2,$3,$4,$5,$6) RETURNING id, created_at, updated_at`,
		p.Title, p.Body, p.CoverPath, p.MediaPaths, p.PlatformFields, p.Status,
	).Scan(&p.ID, &p.CreatedAt, &p.UpdatedAt)
}

func (s *Store) ListPosts(ctx context.Context) ([]models.Post, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, title, body, cover_path, media_paths, platform_fields, status, created_at, updated_at
		FROM posts ORDER BY updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Post
	for rows.Next() {
		var p models.Post
		if err := rows.Scan(&p.ID, &p.Title, &p.Body, &p.CoverPath, &p.MediaPaths, &p.PlatformFields, &p.Status, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) GetPost(ctx context.Context, id uuid.UUID) (*models.Post, error) {
	var p models.Post
	err := s.Pool.QueryRow(ctx, `
		SELECT id, title, body, cover_path, media_paths, platform_fields, status, created_at, updated_at
		FROM posts WHERE id=$1`, id).
		Scan(&p.ID, &p.Title, &p.Body, &p.CoverPath, &p.MediaPaths, &p.PlatformFields, &p.Status, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Store) UpdatePost(ctx context.Context, p *models.Post) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE posts SET title=$2, body=$3, cover_path=$4, media_paths=$5, platform_fields=$6, status=$7, updated_at=now()
		WHERE id=$1`, p.ID, p.Title, p.Body, p.CoverPath, p.MediaPaths, p.PlatformFields, p.Status)
	return err
}

func (s *Store) DeletePost(ctx context.Context, id uuid.UUID) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM posts WHERE id=$1`, id)
	return err
}

func (s *Store) StampPostTimes(ctx context.Context, id uuid.UUID, createdAt, updatedAt time.Time) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE posts SET created_at=$2, updated_at=$3 WHERE id=$1`, id, createdAt, updatedAt)
	return err
}

// FindPostByStudioRef finds a post previously imported from dsh.
func (s *Store) FindPostByStudioRef(ctx context.Context, dshKey, noteID, accountID, dshID string) (*models.Post, error) {
	var p models.Post
	err := s.Pool.QueryRow(ctx, `
		SELECT id, title, body, cover_path, media_paths, platform_fields, status, created_at, updated_at
		FROM posts
		WHERE ($1 <> '' AND platform_fields->>'dsh_key' = $1)
		   OR ($2 <> '' AND platform_fields->>'note_id' = $2)
		   OR ($3 <> '' AND $4 <> '' AND platform_fields->>'account_id' = $3 AND platform_fields->>'dsh_id' = $4)
		ORDER BY updated_at DESC
		LIMIT 1`, dshKey, noteID, accountID, dshID).
		Scan(&p.ID, &p.Title, &p.Body, &p.CoverPath, &p.MediaPaths, &p.PlatformFields, &p.Status, &p.CreatedAt, &p.UpdatedAt)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Store) CreatePublishTask(ctx context.Context, t *models.PublishTask) error {
	return s.Pool.QueryRow(ctx, `
		INSERT INTO publish_tasks (post_id, account_id, scheduled_at, status)
		VALUES ($1,$2,$3,$4) RETURNING id, created_at, updated_at`,
		t.PostID, t.AccountID, t.ScheduledAt, t.Status,
	).Scan(&t.ID, &t.CreatedAt, &t.UpdatedAt)
}

func (s *Store) ListPublishTasks(ctx context.Context) ([]models.PublishTask, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT t.id, t.post_id, t.account_id, t.scheduled_at, t.status, t.remote_url, t.error, t.started_at, t.finished_at, t.created_at, t.updated_at,
		       p.title, a.display_name, a.platform
		FROM publish_tasks t
		JOIN posts p ON p.id = t.post_id
		JOIN accounts a ON a.id = t.account_id
		ORDER BY t.scheduled_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.PublishTask
	for rows.Next() {
		var t models.PublishTask
		if err := rows.Scan(&t.ID, &t.PostID, &t.AccountID, &t.ScheduledAt, &t.Status, &t.RemoteURL, &t.Error, &t.StartedAt, &t.FinishedAt, &t.CreatedAt, &t.UpdatedAt, &t.PostTitle, &t.AccountName, &t.AccountPlatform); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) GetPublishTask(ctx context.Context, id uuid.UUID) (*models.PublishTask, error) {
	var t models.PublishTask
	err := s.Pool.QueryRow(ctx, `
		SELECT id, post_id, account_id, scheduled_at, status, remote_url, error, started_at, finished_at, created_at, updated_at
		FROM publish_tasks WHERE id=$1`, id).
		Scan(&t.ID, &t.PostID, &t.AccountID, &t.ScheduledAt, &t.Status, &t.RemoteURL, &t.Error, &t.StartedAt, &t.FinishedAt, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (s *Store) UpdatePublishTask(ctx context.Context, t *models.PublishTask) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE publish_tasks SET status=$2, remote_url=$3, error=$4, started_at=$5, finished_at=$6, updated_at=now()
		WHERE id=$1`, t.ID, t.Status, t.RemoteURL, t.Error, t.StartedAt, t.FinishedAt)
	return err
}

func (s *Store) FindPublishTaskByPostAccount(ctx context.Context, postID, accountID uuid.UUID) (*models.PublishTask, error) {
	var t models.PublishTask
	err := s.Pool.QueryRow(ctx, `
		SELECT id, post_id, account_id, scheduled_at, status, remote_url, error, started_at, finished_at, created_at, updated_at
		FROM publish_tasks WHERE post_id=$1 AND account_id=$2
		ORDER BY created_at DESC LIMIT 1`, postID, accountID).
		Scan(&t.ID, &t.PostID, &t.AccountID, &t.ScheduledAt, &t.Status, &t.RemoteURL, &t.Error, &t.StartedAt, &t.FinishedAt, &t.CreatedAt, &t.UpdatedAt)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (s *Store) InsertPublishTask(ctx context.Context, t *models.PublishTask) error {
	return s.Pool.QueryRow(ctx, `
		INSERT INTO publish_tasks (post_id, account_id, scheduled_at, status, remote_url, error, started_at, finished_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id, created_at, updated_at`,
		t.PostID, t.AccountID, t.ScheduledAt, t.Status, t.RemoteURL, t.Error, t.StartedAt, t.FinishedAt,
	).Scan(&t.ID, &t.CreatedAt, &t.UpdatedAt)
}

func (s *Store) CountSuccessfulPublishesOnDay(ctx context.Context, accountID uuid.UUID, day time.Time, timezone string) (int64, error) {
	if strings.TrimSpace(timezone) == "" {
		timezone = "Asia/Shanghai"
	}
	var n int64
	err := s.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM publish_tasks
		WHERE account_id=$1 AND status='success'
		  AND ((COALESCE(finished_at, scheduled_at) AT TIME ZONE $3)::date = $2::date)`,
		accountID, day.Format("2006-01-02"), timezone,
	).Scan(&n)
	return n, err
}

func (s *Store) ClaimDuePublishTasks(ctx context.Context, limit int) ([]models.PublishTask, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx, `
		SELECT id FROM publish_tasks
		WHERE status='pending' AND scheduled_at <= now()
		ORDER BY scheduled_at ASC
		LIMIT $1
		FOR UPDATE SKIP LOCKED`, limit)
	if err != nil {
		return nil, err
	}
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()

	var out []models.PublishTask
	now := time.Now()
	for _, id := range ids {
		_, err := tx.Exec(ctx, `UPDATE publish_tasks SET status='running', started_at=$2, updated_at=now() WHERE id=$1`, id, now)
		if err != nil {
			return nil, err
		}
		t, err := s.getPublishTaskTx(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) getPublishTaskTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) (*models.PublishTask, error) {
	var t models.PublishTask
	err := tx.QueryRow(ctx, `
		SELECT id, post_id, account_id, scheduled_at, status, remote_url, error, started_at, finished_at, created_at, updated_at
		FROM publish_tasks WHERE id=$1`, id).
		Scan(&t.ID, &t.PostID, &t.AccountID, &t.ScheduledAt, &t.Status, &t.RemoteURL, &t.Error, &t.StartedAt, &t.FinishedAt, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (s *Store) UpsertMetrics(ctx context.Context, m *models.MetricsSnapshot) error {
	if m.Raw == nil {
		m.Raw = json.RawMessage(`{}`)
	}
	day := m.MetricDate.Format("2006-01-02")
	if m.PostID == nil {
		return s.Pool.QueryRow(ctx, `
			INSERT INTO metrics_snapshots (account_id, post_id, metric_date, followers, following, posts, posts_new, views, likes, comments, shares, raw)
			VALUES ($1,NULL,$2::date,$3,$4,$5,$6,$7,$8,$9,$10,$11)
			ON CONFLICT (account_id, metric_date) WHERE post_id IS NULL DO UPDATE SET
				followers=EXCLUDED.followers, following=EXCLUDED.following, posts=EXCLUDED.posts,
				posts_new=EXCLUDED.posts_new, views=EXCLUDED.views, likes=EXCLUDED.likes,
				comments=EXCLUDED.comments, shares=EXCLUDED.shares, raw=EXCLUDED.raw
			RETURNING id, created_at`,
			m.AccountID, day, m.Followers, m.Following, m.Posts, m.PostsNew, m.Views, m.Likes, m.Comments, m.Shares, m.Raw,
		).Scan(&m.ID, &m.CreatedAt)
	}
	return s.Pool.QueryRow(ctx, `
		INSERT INTO metrics_snapshots (account_id, post_id, metric_date, followers, following, posts, posts_new, views, likes, comments, shares, raw)
		VALUES ($1,$2,$3::date,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		ON CONFLICT (account_id, post_id, metric_date) WHERE post_id IS NOT NULL DO UPDATE SET
			followers=EXCLUDED.followers, following=EXCLUDED.following, posts=EXCLUDED.posts,
			posts_new=EXCLUDED.posts_new, views=EXCLUDED.views, likes=EXCLUDED.likes,
			comments=EXCLUDED.comments, shares=EXCLUDED.shares, raw=EXCLUDED.raw
		RETURNING id, created_at`,
		m.AccountID, m.PostID, day, m.Followers, m.Following, m.Posts, m.PostsNew, m.Views, m.Likes, m.Comments, m.Shares, m.Raw,
	).Scan(&m.ID, &m.CreatedAt)
}

// MergeDayActivity upserts posts_new / views for a calendar day without wiping profile counters.
func (s *Store) MergeDayActivity(ctx context.Context, accountID uuid.UUID, day time.Time, postsNew, views int64, setPosts, setViews bool, raw json.RawMessage) error {
	if raw == nil {
		raw = json.RawMessage(`{}`)
	}
	d := day.Format("2006-01-02")
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO metrics_snapshots (account_id, post_id, metric_date, followers, following, posts, posts_new, views, likes, comments, shares, raw)
		VALUES ($1,NULL,$2::date,0,0,0,$3,$4,0,0,0,$5)
		ON CONFLICT (account_id, metric_date) WHERE post_id IS NULL DO UPDATE SET
			posts_new = CASE WHEN $6::bool THEN EXCLUDED.posts_new ELSE metrics_snapshots.posts_new END,
			views     = CASE WHEN $7::bool THEN EXCLUDED.views ELSE metrics_snapshots.views END,
			raw       = COALESCE(metrics_snapshots.raw, '{}'::jsonb) || EXCLUDED.raw`,
		accountID, d, postsNew, views, raw, setPosts, setViews,
	)
	return err
}

// GetAccountMetricsOnDay returns the account-level snapshot for a date, if any.
func (s *Store) GetAccountMetricsOnDay(ctx context.Context, accountID uuid.UUID, day time.Time) (*models.MetricsSnapshot, error) {
	var m models.MetricsSnapshot
	err := s.Pool.QueryRow(ctx, `
		SELECT id, account_id, post_id, metric_date, followers, following, posts, posts_new, views, likes, comments, shares, raw, created_at
		FROM metrics_snapshots
		WHERE account_id=$1 AND post_id IS NULL AND metric_date=$2::date`,
		accountID, day.Format("2006-01-02"),
	).Scan(&m.ID, &m.AccountID, &m.PostID, &m.MetricDate, &m.Followers, &m.Following, &m.Posts, &m.PostsNew, &m.Views, &m.Likes, &m.Comments, &m.Shares, &m.Raw, &m.CreatedAt)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (s *Store) ListMetrics(ctx context.Context, accountID *uuid.UUID, from, to *time.Time) ([]models.MetricsSnapshot, error) {
	q := `SELECT id, account_id, post_id, metric_date, followers, following, posts, posts_new, views, likes, comments, shares, raw, created_at FROM metrics_snapshots WHERE 1=1`
	args := []any{}
	n := 1
	if accountID != nil {
		q += fmt.Sprintf(` AND account_id=$%d`, n)
		args = append(args, *accountID)
		n++
	}
	if from != nil {
		q += fmt.Sprintf(` AND metric_date >= $%d::date`, n)
		args = append(args, from.Format("2006-01-02"))
		n++
	}
	if to != nil {
		q += fmt.Sprintf(` AND metric_date <= $%d::date`, n)
		args = append(args, to.Format("2006-01-02"))
		n++
	}
	q += ` ORDER BY metric_date ASC, account_id ASC`
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.MetricsSnapshot
	for rows.Next() {
		var m models.MetricsSnapshot
		if err := rows.Scan(&m.ID, &m.AccountID, &m.PostID, &m.MetricDate, &m.Followers, &m.Following, &m.Posts, &m.PostsNew, &m.Views, &m.Likes, &m.Comments, &m.Shares, &m.Raw, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) EnqueueJob(ctx context.Context, typ string, payload any, runAt time.Time) (uuid.UUID, error) {
	b, _ := json.Marshal(payload)
	var id uuid.UUID
	err := s.Pool.QueryRow(ctx, `
		INSERT INTO jobs (type, payload, run_at) VALUES ($1,$2,$3) RETURNING id`, typ, b, runAt).Scan(&id)
	return id, err
}

func (s *Store) ClaimJobs(ctx context.Context, limit int) ([]models.Job, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx, `
		SELECT id, type, payload, run_at, status, attempts, last_error, created_at, updated_at
		FROM jobs WHERE status='pending' AND run_at <= now()
		ORDER BY run_at ASC LIMIT $1 FOR UPDATE SKIP LOCKED`, limit)
	if err != nil {
		return nil, err
	}
	var jobs []models.Job
	for rows.Next() {
		var j models.Job
		if err := rows.Scan(&j.ID, &j.Type, &j.Payload, &j.RunAt, &j.Status, &j.Attempts, &j.LastError, &j.CreatedAt, &j.UpdatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		jobs = append(jobs, j)
	}
	rows.Close()

	for i := range jobs {
		_, err := tx.Exec(ctx, `UPDATE jobs SET status='running', attempts=attempts+1, updated_at=now() WHERE id=$1`, jobs[i].ID)
		if err != nil {
			return nil, err
		}
		jobs[i].Status = models.JobRunning
		jobs[i].Attempts++
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return jobs, nil
}

func (s *Store) FinishJob(ctx context.Context, id uuid.UUID, status models.JobStatus, lastErr *string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE jobs SET status=$2, last_error=$3, updated_at=now() WHERE id=$1`, id, status, lastErr)
	return err
}

func (s *Store) GetAppSetting(ctx context.Context, key string) (json.RawMessage, error) {
	var raw json.RawMessage
	err := s.Pool.QueryRow(ctx, `SELECT value FROM app_settings WHERE key=$1`, key).Scan(&raw)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return raw, nil
}

func (s *Store) PutAppSetting(ctx context.Context, key string, value any) error {
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO app_settings (key, value, updated_at) VALUES ($1,$2,now())
		ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value, updated_at=now()`, key, b)
	return err
}

func (s *Store) GetFeishuSettings(ctx context.Context) (notify.FeishuSettings, error) {
	cfg := notify.DefaultFeishuSettings()
	raw, err := s.GetAppSetting(ctx, "feishu")
	if err != nil {
		return cfg, err
	}
	if raw == nil {
		return cfg, nil
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func (s *Store) PutFeishuSettings(ctx context.Context, cfg notify.FeishuSettings) error {
	return s.PutAppSetting(ctx, "feishu", cfg)
}

func (s *Store) ListAccountsByStatus(ctx context.Context, status models.AccountStatus) ([]models.Account, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, platform, display_name, status, obscura_identity, fingerprint_seed, storage_path, proxy_url, COALESCE(timezone,'Asia/Shanghai'), meta, last_login_at, created_at, updated_at
		FROM accounts WHERE status=$1`, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Account
	for rows.Next() {
		var a models.Account
		if err := rows.Scan(&a.ID, &a.Platform, &a.DisplayName, &a.Status, &a.ObscuraIdentity, &a.FingerprintSeed, &a.StoragePath, &a.ProxyURL, &a.Timezone, &a.Meta, &a.LastLoginAt, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
