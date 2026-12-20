package login

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProfileFromXMultiList(t *testing.T) {
	body := []byte(`{"users":[
		{"user_id":"1","name":"Other","screen_name":"other","avatar_image_url":"https://a/o.jpg"},
		{"user_id":"283366627","name":" 0xJessdy ","screen_name":"chrisjessdy","avatar_image_url":"https://a/j.jpg"}
	]}`)
	got := profileFromXMultiList(body, "283366627")
	want := Profile{Name: "0xJessdy", ID: "@chrisjessdy", Avatar: "https://a/j.jpg"}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestProfileFromXMultiListUsesHandleWhenNameMissing(t *testing.T) {
	got := profileFromXMultiList([]byte(`{"users":[{"user_id":"9","screen_name":"only_handle"}]}`), "9")
	if got.Name != "only_handle" || got.ID != "@only_handle" {
		t.Fatalf("got %+v", got)
	}
}

func TestProfileFromXMultiListRejectsUnmatchedUsers(t *testing.T) {
	body := []byte(`{"users":[
		{"user_id":"1","name":"A","screen_name":"a"},
		{"user_id":"2","name":"B","screen_name":"b"}
	]}`)
	if got := profileFromXMultiList(body, "9"); got != (Profile{}) {
		t.Fatalf("got %+v", got)
	}
}

func TestResolveXProfileReadsMultiList(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/i/api/1.1/account/multi/list.json" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("x-csrf-token") != "csrf" || r.Header.Get("Cookie") == "" {
			http.Error(w, "missing session", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"users": []map[string]string{{
				"user_id":          "283366627",
				"name":             "0xJessdy",
				"screen_name":      "chrisjessdy",
				"avatar_image_url": "https://a/j.jpg",
			}},
		})
	}))
	defer srv.Close()

	origList, origVerify, origSettings := xMultiListURLs, xVerifyURLs, xSettingsURLs
	xMultiListURLs = []string{srv.URL + "/i/api/1.1/account/multi/list.json"}
	xVerifyURLs = []string{srv.URL + "/gone"}
	xSettingsURLs = []string{srv.URL + "/gone"}
	t.Cleanup(func() {
		xMultiListURLs, xVerifyURLs, xSettingsURLs = origList, origVerify, origSettings
	})

	got := resolveXProfile(context.Background(), []chromeCookie{
		{Name: "auth_token", Value: "tok", Domain: ".x.com"},
		{Name: "ct0", Value: "csrf", Domain: ".x.com"},
		{Name: "twid", Value: "u%3D283366627", Domain: ".x.com"},
	})
	want := Profile{Name: "0xJessdy", ID: "@chrisjessdy", Avatar: "https://a/j.jpg"}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestResolveXProfileKeepsNumericIDWhenLookupFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer srv.Close()

	origList, origVerify, origSettings := xMultiListURLs, xVerifyURLs, xSettingsURLs
	xMultiListURLs = []string{srv.URL + "/list"}
	xVerifyURLs = []string{srv.URL + "/verify"}
	xSettingsURLs = []string{srv.URL + "/settings"}
	t.Cleanup(func() {
		xMultiListURLs, xVerifyURLs, xSettingsURLs = origList, origVerify, origSettings
	})

	got := resolveXProfile(context.Background(), []chromeCookie{
		{Name: "auth_token", Value: "tok", Domain: ".x.com"},
		{Name: "twid", Value: "u=42", Domain: ".x.com"},
	})
	if got.Name != "" || got.ID != "42" {
		t.Fatalf("got %+v", got)
	}
}
