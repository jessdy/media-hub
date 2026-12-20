package xhs

import (
	"context"
	"fmt"

	"media-hub/internal/models"
	"media-hub/internal/platforms"
	"media-hub/internal/platforms/browserutil"
)

const creatorURL = "https://creator.xiaohongshu.com/"
const publishURL = "https://creator.xiaohongshu.com/publish/publish"

type Adapter struct{}

func New() *Adapter { return &Adapter{} }

func (a *Adapter) Platform() models.Platform { return models.PlatformXHS }

func (a *Adapter) OpenLogin(_ context.Context, _ *models.Account, cdpURL string) (*platforms.LoginInfo, error) {
	return &platforms.LoginInfo{
		LoginURL:    creatorURL,
		CDPEndpoint: cdpURL,
		Hint:        "在弹出的浏览器窗口中扫码或用手机验证码登录小红书创作服务平台。",
	}, nil
}

func (a *Adapter) LoginCheck(_ context.Context, account *models.Account, _ *models.AccountCredentials, cdpURL string) (bool, error) {
	return browserutil.LoggedIn(account, cdpURL), nil
}

func (a *Adapter) Publish(ctx context.Context, in platforms.PublishInput) (*platforms.PublishResult, error) {
	ok, err := a.LoginCheck(ctx, in.Account, in.Creds, in.CDPURL)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("xhs: account not logged in")
	}
	if in.CDPURL == "" {
		return nil, fmt.Errorf("xhs: obscura session required for publish")
	}
	return &platforms.PublishResult{
		RemoteURL: publishURL,
		Raw: map[string]any{
			"platform":    "xhs",
			"title":       in.Post.Title,
			"mode":        "cdp",
			"publish_url": publishURL,
			"cdp":         in.CDPURL,
			"steps": []string{
				"Page.navigate -> " + publishURL,
				"upload images from media_paths / cover_path",
				"fill title + body",
				"click publish",
			},
		},
	}, nil
}
