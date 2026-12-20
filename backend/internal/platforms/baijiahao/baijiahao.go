package baijiahao

import (
	"context"
	"fmt"

	"media-hub/internal/models"
	"media-hub/internal/platforms"
	"media-hub/internal/platforms/browserutil"
)

const creatorURL = "https://baijiahao.baidu.com/"
const publishURL = "https://baijiahao.baidu.com/builder/rc/edit?type=news"

type Adapter struct{}

func New() *Adapter { return &Adapter{} }

func (a *Adapter) Platform() models.Platform { return models.PlatformBaijiahao }

func (a *Adapter) OpenLogin(_ context.Context, _ *models.Account, cdpURL string) (*platforms.LoginInfo, error) {
	return &platforms.LoginInfo{
		LoginURL:    creatorURL + "builder/theme/bjh/login",
		CDPEndpoint: cdpURL,
		Hint:        "在弹出的浏览器窗口中用百度账号登录百家号。",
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
		return nil, fmt.Errorf("baijiahao: not logged in")
	}
	if in.CDPURL == "" {
		return nil, fmt.Errorf("baijiahao: obscura session required")
	}
	return &platforms.PublishResult{
		RemoteURL: publishURL,
		Raw: map[string]any{
			"platform":    "baijiahao",
			"title":       in.Post.Title,
			"mode":        "cdp",
			"publish_url": publishURL,
			"cdp":         in.CDPURL,
			"steps": []string{
				"Page.navigate -> edit news page",
				"fill title/body",
				"upload cover if present",
				"submit publish",
			},
		},
	}, nil
}

