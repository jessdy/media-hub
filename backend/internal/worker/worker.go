package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"media-hub/internal/db"
	"media-hub/internal/models"
	"media-hub/internal/notify"
	"media-hub/internal/obscura"
	"media-hub/internal/platforms"
	"media-hub/internal/stats"
)

type Worker struct {
	Store    *db.Store
	Obscura  *obscura.Manager
	Registry *platforms.Registry
	Notify   *notify.Notifier
	Log      *zap.Logger
}

func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	// daily metrics schedule bootstrap
	go w.scheduleDailyMetrics(ctx)

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.tickPublish(ctx)
			w.tickJobs(ctx)
		}
	}
}

func (w *Worker) scheduleDailyMetrics(ctx context.Context) {
	t := time.NewTicker(1 * time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			_, _ = w.Store.EnqueueJob(ctx, "collect_metrics", map[string]any{}, time.Now())
		}
	}
}

func (w *Worker) tickPublish(ctx context.Context) {
	tasks, err := w.Store.ClaimDuePublishTasks(ctx, 5)
	if err != nil {
		w.Log.Warn("claim publish tasks", zap.Error(err))
		return
	}
	for i := range tasks {
		t := tasks[i]
		w.runPublish(ctx, &t)
	}
}

func (w *Worker) runPublish(ctx context.Context, t *models.PublishTask) {
	now := time.Now()
	var post *models.Post
	var acc *models.Account
	finish := func(status models.TaskStatus, remote *string, errMsg *string) {
		t.Status = status
		t.RemoteURL = remote
		t.Error = errMsg
		t.FinishedAt = &now
		_ = w.Store.UpdatePublishTask(ctx, t)
		if w.Notify != nil {
			w.Notify.PublishResult(ctx, t, acc, post)
		}
	}

	var err error
	post, err = w.Store.GetPost(ctx, t.PostID)
	if err != nil {
		msg := err.Error()
		finish(models.TaskFailed, nil, &msg)
		return
	}
	acc, err = w.Store.GetAccount(ctx, t.AccountID)
	if err != nil {
		msg := err.Error()
		finish(models.TaskFailed, nil, &msg)
		return
	}
	adapter, ok := w.Registry.Get(acc.Platform)
	if !ok {
		msg := "adapter not found"
		finish(models.TaskFailed, nil, &msg)
		return
	}
	creds, _ := w.Store.GetCredentials(ctx, acc.ID)

	cdp := ""
	needsBrowser := acc.Platform != models.PlatformWechatMP &&
		!(acc.Platform == models.PlatformX && creds != nil && creds.APIKey != nil && *creds.APIKey != "")
	if needsBrowser {
		sess, err := w.Obscura.Start(ctx, acc.ObscuraIdentity)
		if err != nil {
			msg := err.Error()
			finish(models.TaskFailed, nil, &msg)
			return
		}
		cdp = sess.Endpoint
		w.Obscura.Touch(acc.ObscuraIdentity)
	}

	res, err := adapter.Publish(ctx, platforms.PublishInput{
		Account: acc,
		Post:    post,
		Creds:   creds,
		CDPURL:  cdp,
	})
	if err != nil {
		msg := err.Error()
		finish(models.TaskFailed, nil, &msg)
		return
	}
	url := res.RemoteURL
	finish(models.TaskSuccess, &url, nil)
}

func (w *Worker) tickJobs(ctx context.Context) {
	jobs, err := w.Store.ClaimJobs(ctx, 10)
	if err != nil {
		w.Log.Warn("claim jobs", zap.Error(err))
		return
	}
	for i := range jobs {
		j := jobs[i]
		var lastErr *string
		status := models.JobDone
		if err := w.handleJob(ctx, &j); err != nil {
			msg := err.Error()
			lastErr = &msg
			status = models.JobFailed
			w.Log.Warn("job failed", zap.String("type", j.Type), zap.Error(err))
		}
		_ = w.Store.FinishJob(ctx, j.ID, status, lastErr)
	}
}

func (w *Worker) handleJob(ctx context.Context, j *models.Job) error {
	switch j.Type {
	case "collect_metrics":
		return w.collectMetrics(ctx, j.Payload)
	default:
		w.Log.Warn("unknown job type", zap.String("type", j.Type))
		return nil
	}
}

func (w *Worker) collectMetrics(ctx context.Context, payload json.RawMessage) error {
	var p struct {
		AccountID string `json:"account_id"`
	}
	_ = json.Unmarshal(payload, &p)

	var accounts []models.Account
	var err error
	if p.AccountID != "" {
		id, err := uuid.Parse(p.AccountID)
		if err != nil {
			return err
		}
		acc, err := w.Store.GetAccount(ctx, id)
		if err != nil {
			return err
		}
		accounts = []models.Account{*acc}
	} else {
		accounts, err = w.Store.ListAccounts(ctx, "")
		if err != nil {
			return err
		}
	}

	ref := &stats.Refresher{Store: w.Store, Registry: w.Registry, Obscura: w.Obscura}
	ok, fail := 0, 0
	for i := range accounts {
		acc := &accounts[i]
		if _, err := ref.RefreshAccount(ctx, acc.ID); err != nil {
			fail++
			w.Log.Debug("metrics skip", zap.String("account", acc.DisplayName), zap.Error(err))
			continue
		}
		ok++
	}
	if w.Notify != nil {
		w.Notify.MetricsDone(ctx, fmt.Sprintf("成功 %d · 跳过/失败 %d · 共 %d 个账号", ok, fail, len(accounts)))
	}
	return nil
}
