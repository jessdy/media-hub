package x

import (
	"context"
	"encoding/json"
	"fmt"

	"media-hub/internal/models"
	"media-hub/internal/platforms"
	"media-hub/internal/platforms/browserutil"
)

type Adapter struct{}

func New() *Adapter { return &Adapter{} }

func (a *Adapter) Platform() models.Platform { return models.PlatformX }

func (a *Adapter) OpenLogin(_ context.Context, _ *models.Account, cdpURL string) (*platforms.LoginInfo, error) {
	return &platforms.LoginInfo{
		LoginURL:    "https://x.com/i/flow/login",
		CDPEndpoint: cdpURL,
		Hint:        "X 不支持带远程调试的浏览器。已打开标准 Chrome 窗口，请完成登录后点「我已完成登录」（也可直接关闭窗口）。也可在「配置凭证」中填写 API Key。",
	}, nil
}

func (a *Adapter) LoginCheck(_ context.Context, account *models.Account, creds *models.AccountCredentials, cdpURL string) (bool, error) {
	if creds != nil && creds.APIKey != nil && *creds.APIKey != "" {
		return true, nil
	}
	return browserutil.LoggedIn(account, cdpURL), nil
}

func (a *Adapter) Publish(ctx context.Context, in platforms.PublishInput) (*platforms.PublishResult, error) {
	text := in.Post.Title
	if in.Post.Body != "" {
		if text != "" {
			text += "\n\n"
		}
		text += in.Post.Body
	}
	if len([]rune(text)) > 280 {
		text = string([]rune(text)[:280])
	}

	if in.Creds != nil && in.Creds.APIKey != nil && *in.Creds.APIKey != "" {
		body, code, err := platforms.PostJSON(ctx,
			"https://api.twitter.com/2/tweets",
			map[string]string{"Authorization": "Bearer " + *in.Creds.APIKey},
			map[string]any{"text": text},
		)
		if err != nil {
			return nil, err
		}
		var resp struct {
			Data struct {
				ID   string `json:"id"`
				Text string `json:"text"`
			} `json:"data"`
			Detail string `json:"detail"`
			Title  string `json:"title"`
		}
		_ = json.Unmarshal(body, &resp)
		if code >= 300 || resp.Data.ID == "" {
			return nil, fmt.Errorf("x api: http=%d %s %s body=%s", code, resp.Title, resp.Detail, string(body))
		}
		url := "https://x.com/i/web/status/" + resp.Data.ID
		return &platforms.PublishResult{RemoteURL: url, Raw: map[string]any{"id": resp.Data.ID}}, nil
	}

	ok, _ := a.LoginCheck(ctx, in.Account, in.Creds, in.CDPURL)
	if !ok || in.CDPURL == "" {
		return nil, fmt.Errorf("x: need API key or active Obscura login session")
	}
	return &platforms.PublishResult{
		RemoteURL: "https://x.com/compose/post",
		Raw: map[string]any{
			"mode": "cdp",
			"text": text,
			"cdp":  in.CDPURL,
			"steps": []string{
				"Page.navigate -> compose",
				"fill tweet text",
				"click post",
			},
		},
	}, nil
}

