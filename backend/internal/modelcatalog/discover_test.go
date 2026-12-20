package modelcatalog

import "testing"

func TestParseRemoteModels(t *testing.T) {
	list, err := ParseRemoteModels([]byte(`{"object":"list","data":[{"id":"qwen-plus","owned_by":"dashscope"},{"id":"gpt-4.1"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != "gpt-4.1" || list[1].ID != "qwen-plus" || list[1].OwnedBy != "dashscope" {
		t.Fatalf("unexpected list %#v", list)
	}
	list, err = ParseRemoteModels([]byte(`{"models":["local-a","local-b"]}`))
	if err != nil || len(list) != 2 || list[0].ID != "local-a" {
		t.Fatalf("string models %#v %v", list, err)
	}
}

func TestSlugModelAlias(t *testing.T) {
	if got := slugModelAlias("gpt-4.1"); got != "gpt-4-1" {
		t.Fatalf("slug %q", got)
	}
	if got := slugModelAlias("4o-mini"); got != "m-4o-mini" {
		t.Fatalf("slug %q", got)
	}
	if !modelAliasRe.MatchString(slugModelAlias("Qwen Plus")) {
		t.Fatal("slug should match alias rule")
	}
}
