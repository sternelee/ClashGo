package profile

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseUserInfo(t *testing.T) {
	ui := ParseUserInfo("upload=100; download=200; total=1000; expire=1700000000")
	if ui == nil || ui.Upload != 100 || ui.Download != 200 || ui.Total != 1000 || ui.Expire != 1700000000 {
		t.Fatalf("userinfo = %+v", ui)
	}
	if ui.Used() != 300 {
		t.Fatalf("used = %d", ui.Used())
	}
	if ParseUserInfo("garbage") != nil {
		t.Fatal("garbage parsed as userinfo")
	}
	if ui := ParseUserInfo("total=0"); ui == nil || ui.Total != 0 {
		t.Fatalf("zero total = %+v", ui)
	}
}

func TestFetchParsesHeaders(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Subscription-Userinfo", "upload=1; download=2; total=100; expire=1800000000")
		w.Header().Set("Profile-Update-Interval", "24")
		w.Header().Set("Profile-Web-Page-Url", "https://example.com/user")
		w.Header().Set("Content-Disposition", `attachment; filename="my sub.yaml"`)
		fmt.Fprint(w, "mode: rule\n")
	}))
	defer srv.Close()
	data, name, meta, err := Fetch(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if string(data) != "mode: rule\n" || name != "my sub.yaml" {
		t.Fatalf("data=%q name=%q", data, name)
	}
	if meta.UserInfo == nil || meta.UserInfo.Total != 100 || meta.UpdateInterval != 24 || meta.HomeURL != "https://example.com/user" {
		t.Fatalf("meta = %+v", meta)
	}
}
