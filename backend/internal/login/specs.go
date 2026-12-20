package login

import (
	"context"
	"net/url"
	"regexp"
	"strings"

	"media-hub/internal/models"
)

// CookieRef names a cookie; Domain is matched as a suffix of the cookie domain.
type CookieRef struct {
	Domain string
	Name   string
}

// Spec describes how to recognise a finished login on one platform and where
// that platform exposes the logged-in account's name and ID.
type Spec struct {
	Label string
	// HomeURL is opened once after login when the page has not shown the
	// account's profile by itself.
	HomeURL string
	// Hosts are the origins on which Probe URLs and the DOM script may run.
	Hosts []string
	// AuthCookies only exist while logged in. A value that appears or changes
	// after the window opened means the platform issued a new session.
	AuthCookies []CookieRef
	// LoggedInURLs are URL fragments only reachable while logged in.
	LoggedInURLs []string
	// IDCookie carries the account ID, used when no response revealed one.
	IDCookie string
	Rules    []Rule
	// DOM is a JS expression evaluated in the page that yields
	// {name, id, avatar} or null.
	DOM string
	// Natural opens a plain Chrome window with no remote debugging. Use it
	// for platforms that refuse automation-controlled browsers (notably X).
	// Cookies are harvested after the window closes.
	Natural bool
	// Resolve looks up the account profile from harvested cookies when the
	// login window itself cannot be inspected (Natural mode).
	Resolve func(ctx context.Context, cookies []chromeCookie) Profile
}

// DefaultSpecs covers every supported platform.
var DefaultSpecs = map[models.Platform]Spec{
	models.PlatformXHS: {
		Label:   "小红书",
		HomeURL: "https://creator.xiaohongshu.com/new/home",
		Hosts:   []string{"creator.xiaohongshu.com"},
		AuthCookies: []CookieRef{
			// Creator login currently issues the site session cookies. The older
			// creator token names are kept so an existing jar still counts.
			{"xiaohongshu.com", "web_session"},
			{"xiaohongshu.com", "id_token"},
			{"xiaohongshu.com", "access-token-creator.xiaohongshu.com"},
			{"xiaohongshu.com", "galaxy_creator_session_id"},
			{"xiaohongshu.com", "customer-sso-sid"},
		},
		LoggedInURLs: []string{"creator.xiaohongshu.com/new/"},
		IDCookie:     "x-user-id-creator.xiaohongshu.com",
		Rules: []Rule{
			{
				Match:  "/api/galaxy/user/info",
				Probe:  "/api/galaxy/user/info",
				Name:   []string{"data.userName", "data.nickName", "data.name"},
				ID:     []string{"data.redId", "data.userId"},
				Avatar: []string{"data.userAvatar"},
			},
			{
				Match:  "/api/galaxy/creator/home/personal_info",
				Probe:  "/api/galaxy/creator/home/personal_info",
				Name:   []string{"data.name"},
				ID:     []string{"data.red_num"},
				Avatar: []string{"data.avatar"},
			},
		},
	},
	models.PlatformToutiao: {
		Label:   "头条",
		HomeURL: "https://mp.toutiao.com/profile_v4/index",
		Hosts:   []string{"mp.toutiao.com"},
		AuthCookies: []CookieRef{
			{"toutiao.com", "sessionid"},
			{"toutiao.com", "sessionid_ss"},
		},
		LoggedInURLs: []string{"mp.toutiao.com/profile_v4"},
		Rules: []Rule{
			{
				Match:  "/mp/agw/media/get_media_info",
				Probe:  "/mp/agw/media/get_media_info",
				Name:   []string{"data.user.screen_name", "data.media.name", "data.user.name"},
				ID:     []string{"data.user.id_str", "data.user.user_id_str", "data.user.id", "data.user.user_id", "data.media.id"},
				Avatar: []string{"data.user.https_avatar_url", "data.user.avatar_url"},
			},
			{
				Match:  "/mp/agw/creator_center/user_info",
				Probe:  "/mp/agw/creator_center/user_info?app_id=1231",
				Name:   []string{"name", "screen_name", "data.name", "data.screen_name"},
				ID:     []string{"user_id_str", "user_id", "data.user_id_str", "data.user_id"},
				Avatar: []string{"avatar_url", "data.avatar_url"},
			},
			{
				Match:  "/passport/account/info",
				Name:   []string{"data.screen_name", "data.name"},
				ID:     []string{"data.user_id_str", "data.user_id"},
				Avatar: []string{"data.avatar_url"},
			},
		},
	},
	models.PlatformBaijiahao: {
		Label:        "百家号",
		HomeURL:      "https://baijiahao.baidu.com/builder/rc/home",
		Hosts:        []string{"baijiahao.baidu.com"},
		AuthCookies:  []CookieRef{{"baidu.com", "BDUSS"}},
		LoggedInURLs: []string{"baijiahao.baidu.com/builder/rc/"},
		Rules: []Rule{
			{
				Match:  "/builder/app/appinfo",
				Probe:  "/builder/app/appinfo",
				Name:   []string{"data.user.name", "data.user.username", "data.user.uname"},
				ID:     []string{"data.user.app_id", "data.user.userid"},
				Avatar: []string{"data.user.avatar"},
			},
		},
	},
	models.PlatformWechatMP: {
		Label:        "公众号",
		HomeURL:      "https://mp.weixin.qq.com/",
		Hosts:        []string{"mp.weixin.qq.com"},
		AuthCookies:  []CookieRef{{"mp.weixin.qq.com", "slave_sid"}},
		LoggedInURLs: []string{"mp.weixin.qq.com/cgi-bin/home"},
		IDCookie:     "slave_user",
		Rules: []Rule{
			{
				Match:    "/cgi-bin/home",
				NameRe:   regexp.MustCompile(`nick_name\s*[:=]\s*["']([^"'\\]{1,60})["']`),
				IDRe:     regexp.MustCompile(`user_name\s*[:=]\s*["'](gh_[0-9a-zA-Z]+)["']`),
				AvatarRe: regexp.MustCompile(`head_img\s*[:=]\s*["']((?:https?:)?//[^"']+)["']`),
			},
		},
		DOM: `(() => {
			const d = (window.wx && ((wx.commonData && wx.commonData.data) || wx.data)) || {};
			const el = document.querySelector('.weui-desktop-account__nickname, .acount_box-nickname');
			const img = document.querySelector('.weui-desktop-account__img');
			const avatar = d.head_img || (window.wx && wx.cgiData && wx.cgiData.head_img) || (img && img.src) || '';
			return { name: d.nick_name || (el ? el.textContent : ''), id: d.user_name || '', avatar };
		})()`,
	},
	models.PlatformX: {
		Label:   "X",
		HomeURL: "https://x.com/home",
		Hosts:   []string{"x.com", "twitter.com"},
		Natural: true,
		Resolve: resolveXProfile,
		AuthCookies: []CookieRef{
			{"x.com", "auth_token"},
			{"twitter.com", "auth_token"},
		},
		LoggedInURLs: []string{"x.com/home"},
		IDCookie:     "twid",
		Rules: []Rule{
			{
				Match: "/Viewer",
				Name: []string{
					"data.viewer.user_results.result.core.name",
					"data.viewer.user_results.result.legacy.name",
				},
				ID: []string{
					"data.viewer.user_results.result.core.screen_name",
					"data.viewer.user_results.result.legacy.screen_name",
				},
				IDPrefix: "@",
			},
			{
				Match:    "/account/multi/list.json",
				Name:     []string{"users.0.name"},
				ID:       []string{"users.0.screen_name"},
				IDPrefix: "@",
				Avatar:   []string{"users.0.avatar_image_url"},
			},
			{
				Match:    "/account/settings.json",
				ID:       []string{"screen_name"},
				IDPrefix: "@",
			},
		},
		DOM: `(() => {
			const b = document.querySelector('[data-testid="SideNav_AccountSwitcher_Button"]');
			if (!b) return null;
			const lines = b.innerText.split('\n').map((s) => s.trim()).filter(Boolean);
			return {
				name: lines.find((s) => !s.startsWith('@')) || '',
				id: lines.find((s) => s.startsWith('@')) || '',
				avatar: '',
			};
		})()`,
	},
}

func (s Spec) ruleFor(rawURL string) int {
	for i, r := range s.Rules {
		if strings.Contains(rawURL, r.Match) {
			return i
		}
	}
	return -1
}

func (s Spec) onHost(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	host := u.Hostname()
	for _, h := range s.Hosts {
		if host == h || strings.HasSuffix(host, "."+h) {
			return true
		}
	}
	return false
}

func (s Spec) loggedInURL(rawURL string) bool {
	for _, frag := range s.LoggedInURLs {
		if strings.Contains(rawURL, frag) {
			return true
		}
	}
	return false
}

// authValues returns the auth cookies present in the jar, keyed by name.
func (s Spec) authValues(cookies []chromeCookie) map[string]string {
	out := map[string]string{}
	for _, c := range cookies {
		if c.Value == "" {
			continue
		}
		domain := strings.TrimPrefix(c.Domain, ".")
		for _, ref := range s.AuthCookies {
			if c.Name == ref.Name && (domain == ref.Domain || strings.HasSuffix(domain, "."+ref.Domain)) {
				out[c.Name] = c.Value
			}
		}
	}
	return out
}

// idFromCookies reads the account ID from IDCookie. X stores it as "u=<id>".
func (s Spec) idFromCookies(cookies []chromeCookie) string {
	if s.IDCookie == "" {
		return ""
	}
	for _, c := range cookies {
		if c.Name != s.IDCookie || c.Value == "" {
			continue
		}
		v := c.Value
		if dec, err := url.QueryUnescape(v); err == nil {
			v = dec
		}
		return clean(strings.TrimPrefix(v, "u="))
	}
	return ""
}
