package login

import (
	"testing"

	"media-hub/internal/models"
)

func TestRuleParse(t *testing.T) {
	tests := []struct {
		name     string
		platform models.Platform
		rule     int
		body     string
		want     Profile
	}{
		{
			name:     "xhs user info prefers the public red id",
			platform: models.PlatformXHS,
			body:     `{"code":0,"data":{"userId":"5f0a","userName":" 小红薯 ","redId":"12345678","userAvatar":"https://a/b.jpg"}}`,
			want:     Profile{Name: "小红薯", ID: "12345678", Avatar: "https://a/b.jpg"},
		},
		{
			name:     "toutiao keeps a 64-bit numeric id exact",
			platform: models.PlatformToutiao,
			body:     `{"data":{"user":{"screen_name":"头条作者","id":7412345678901234567}}}`,
			want:     Profile{Name: "头条作者", ID: "7412345678901234567"},
		},
		{
			name:     "toutiao flat creator_center payload",
			platform: models.PlatformToutiao,
			rule:     1,
			body:     `{"code":0,"name":"头条作者","user_id_str":"99","avatar_url":"https://a/c.png"}`,
			want:     Profile{Name: "头条作者", ID: "99", Avatar: "https://a/c.png"},
		},
		{
			name:     "baijiahao app info",
			platform: models.PlatformBaijiahao,
			body:     `{"errno":0,"data":{"user":{"name":"百家作者","app_id":1699999999999999,"avatar":"//a/d.png"}}}`,
			want:     Profile{Name: "百家作者", ID: "1699999999999999", Avatar: "//a/d.png"},
		},
		{
			name:     "wechat home page is HTML",
			platform: models.PlatformWechatMP,
			body:     `<script>wx.commonData = { data: { nick_name:"我的公众号", user_name:"gh_0123abcd", head_img:"https://wx.qlogo.cn/mmopen/demo/64" } }</script>`,
			want:     Profile{Name: "我的公众号", ID: "gh_0123abcd", Avatar: "https://wx.qlogo.cn/mmopen/demo/64"},
		},
		{
			name:     "x viewer query yields the handle as id",
			platform: models.PlatformX,
			body:     `{"data":{"viewer":{"user_results":{"result":{"legacy":{"name":"Jess","screen_name":"jess_dev"}}}}}}`,
			want:     Profile{Name: "Jess", ID: "@jess_dev"},
		},
		{
			name:     "x multi account list yields the display name",
			platform: models.PlatformX,
			rule:     1,
			body:     `{"users":[{"name":"0xJessdy","screen_name":"chrisjessdy","avatar_image_url":"https://a/j.jpg"}]}`,
			want:     Profile{Name: "0xJessdy", ID: "@chrisjessdy", Avatar: "https://a/j.jpg"},
		},
		{
			name:     "wechat home ignores an empty head image",
			platform: models.PlatformWechatMP,
			body:     `<script>head_img: '', nick_name:"服务号", user_name:"gh_abcd1234", head_img:"https://wx.qlogo.cn/mmopen/svc/64"</script>`,
			want:     Profile{Name: "服务号", ID: "gh_abcd1234", Avatar: "https://wx.qlogo.cn/mmopen/svc/64"},
		},
		{
			name:     "logged-out error payload yields nothing",
			platform: models.PlatformXHS,
			body:     `{"code":-100,"success":false,"msg":"登录已过期","data":{}}`,
			want:     Profile{},
		},
		{
			name:     "zero ids are not ids",
			platform: models.PlatformToutiao,
			body:     `{"data":{"user":{"screen_name":"","id":0}}}`,
			want:     Profile{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got Profile
			got.merge(DefaultSpecs[tt.platform].Rules[tt.rule].parse([]byte(tt.body)))
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestProfileMergeKeepsFirstSource(t *testing.T) {
	p := Profile{Name: "first"}
	p.merge(Profile{Name: "second", ID: "42"})
	if p.Name != "first" || p.ID != "42" {
		t.Errorf("got %+v", p)
	}
}

func TestXHSAuthCookiesUseSiteSession(t *testing.T) {
	xhs := DefaultSpecs[models.PlatformXHS]
	loggedOut := []chromeCookie{
		{Name: "a1", Value: "device", Domain: ".xiaohongshu.com"},
		{Name: "webId", Value: "id", Domain: ".xiaohongshu.com"},
	}
	if got := xhs.authValues(loggedOut); len(got) != 0 {
		t.Fatalf("logged-out jar has auth cookies: %v", got)
	}
	loggedIn := append(loggedOut, chromeCookie{Name: "web_session", Value: "session", Domain: ".xiaohongshu.com"})
	if got := xhs.authValues(loggedIn); got["web_session"] != "session" {
		t.Fatalf("authValues = %v", got)
	}
}

func TestSpecCookies(t *testing.T) {
	x := DefaultSpecs[models.PlatformX]
	jar := []chromeCookie{
		{Name: "guest_id", Value: "v1", Domain: ".x.com"},
		{Name: "auth_token", Value: "tok", Domain: ".x.com"},
		{Name: "auth_token", Value: "other", Domain: ".example.com"},
		{Name: "twid", Value: "u%3D1234567890", Domain: ".x.com"},
	}
	if got := x.authValues(jar); len(got) != 1 || got["auth_token"] != "tok" {
		t.Errorf("authValues = %v", got)
	}
	if got := x.idFromCookies(jar); got != "1234567890" {
		t.Errorf("idFromCookies = %q", got)
	}
	if got := x.authValues(jar[:1]); len(got) != 0 {
		t.Errorf("logged-out jar has auth cookies: %v", got)
	}
}

func TestToObscura(t *testing.T) {
	got := toObscura([]chromeCookie{
		{Name: "sid", Value: "a", Domain: ".toutiao.com", Path: "/", Expires: 1802782210.5, Secure: true, HTTPOnly: true, SameSite: "None"},
		{Name: "tmp", Value: "b", Domain: "mp.toutiao.com", Path: "/", Expires: -1, Session: true},
	})
	if c := got[0]; c.Domain != "toutiao.com" || c.HostOnly || c.Expires == nil || *c.Expires != 1802782210 || c.SameSite != "None" {
		t.Errorf("domain cookie = %+v", c)
	}
	if c := got[1]; c.Domain != "mp.toutiao.com" || !c.HostOnly || c.Expires != nil || c.SameSite != "Lax" {
		t.Errorf("session cookie = %+v", c)
	}
}
