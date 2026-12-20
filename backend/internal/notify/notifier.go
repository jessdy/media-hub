package notify

import (
	"context"
	"fmt"
	"strings"

	"go.uber.org/zap"

	"media-hub/internal/models"
)

// SettingsSource loads Feishu settings from persistence.
type SettingsSource interface {
	GetFeishuSettings(ctx context.Context) (FeishuSettings, error)
}

// Notifier fans out Media Hub events to configured channels.
type Notifier struct {
	Settings SettingsSource
	Feishu   *Feishu
	Log      *zap.Logger
}

func (n *Notifier) feishu(ctx context.Context) (FeishuSettings, bool) {
	if n == nil || n.Settings == nil {
		return FeishuSettings{}, false
	}
	cfg, err := n.Settings.GetFeishuSettings(ctx)
	if err != nil || !cfg.Ready() {
		return cfg, false
	}
	return cfg, true
}

func (n *Notifier) send(ctx context.Context, cfg FeishuSettings, text string) {
	if n.Feishu == nil {
		n.Feishu = NewFeishu()
	}
	if err := n.Feishu.SendText(ctx, cfg, text); err != nil && n.Log != nil {
		n.Log.Warn("feishu push failed", zap.Error(err))
	}
}

func (n *Notifier) PublishResult(ctx context.Context, task *models.PublishTask, account *models.Account, post *models.Post) {
	cfg, ok := n.feishu(ctx)
	if !ok {
		return
	}
	name := accountName(account)
	title := postTitle(post)
	platform := string(account.Platform)
	if task.Status == models.TaskSuccess {
		if !cfg.Events.PublishSuccess {
			return
		}
		msg := fmt.Sprintf("✅ 发布成功\n账号：%s（%s）\n内容：%s", name, platform, title)
		if task.RemoteURL != nil && *task.RemoteURL != "" {
			msg += "\n链接：" + *task.RemoteURL
		}
		n.send(ctx, cfg, msg)
		return
	}
	if task.Status == models.TaskFailed {
		if !cfg.Events.PublishFailed {
			return
		}
		errText := "未知错误"
		if task.Error != nil && *task.Error != "" {
			errText = *task.Error
		}
		n.send(ctx, cfg, fmt.Sprintf("❌ 发布失败\n账号：%s（%s）\n内容：%s\n原因：%s", name, platform, title, errText))
	}
}

func (n *Notifier) LoginExpired(ctx context.Context, account *models.Account) {
	cfg, ok := n.feishu(ctx)
	if !ok || !cfg.Events.LoginExpired {
		return
	}
	n.send(ctx, cfg, fmt.Sprintf("⚠️ 登录可能已过期\n账号：%s（%s）\n请到沫沫工作台重新扫码登录", accountName(account), account.Platform))
}

func (n *Notifier) MetricsDone(ctx context.Context, summary string) {
	cfg, ok := n.feishu(ctx)
	if !ok || !cfg.Events.MetricsDone {
		return
	}
	text := "📊 采数完成"
	if strings.TrimSpace(summary) != "" {
		text += "\n" + summary
	}
	n.send(ctx, cfg, text)
}

func accountName(a *models.Account) string {
	if a == nil {
		return "未知账号"
	}
	if a.DisplayName != "" {
		return a.DisplayName
	}
	return a.ID.String()
}

func postTitle(p *models.Post) string {
	if p == nil {
		return "（无标题）"
	}
	if p.Title != "" {
		return p.Title
	}
	return "（无标题）"
}
