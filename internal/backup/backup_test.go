package backup

import (
	"encoding/json"
	"testing"

	"sternelee/clashgo/internal/profile"
)

func TestExportImportRoundTrip(t *testing.T) {
	src, err := profile.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p1, _ := src.Add(profile.Profile{Name: "Sub", Kind: profile.KindURL, URL: "https://example.com/sub"}, []byte("mode: rule\n"))
	if _, err := src.Add(profile.Profile{Name: "Custom", Kind: profile.KindCustom}, []byte("mode: direct\n")); err != nil {
		t.Fatal(err)
	}
	if err := src.SetActive(p1.ID); err != nil {
		t.Fatal(err)
	}
	settings := []byte(`{"mixedPort":7891,"mode":"global"}`)
	data, err := Export(src, settings)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	var doc Document
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("backup is not JSON: %v", err)
	}
	if doc.Version != Version || len(doc.Profiles) != 2 || doc.ActiveID != p1.ID {
		t.Fatalf("doc = %+v", doc)
	}

	dst, err := profile.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	gotSettings, active, err := Import(data, dst)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	var got, want map[string]any
	if err := json.Unmarshal(gotSettings, &got); err != nil {
		t.Fatalf("restored settings is not JSON: %v", err)
	}
	if err := json.Unmarshal(settings, &want); err != nil {
		t.Fatal(err)
	}
	if got["mixedPort"] != want["mixedPort"] || got["mode"] != want["mode"] {
		t.Fatalf("settings = %s, want %s", gotSettings, settings)
	}
	if active != p1.ID {
		t.Fatalf("active = %q, want %q", active, p1.ID)
	}
	idx, err := dst.List()
	if err != nil || len(idx.Profiles) != 2 {
		t.Fatalf("restored list = %+v, %v", idx, err)
	}
	yamlBytes, err := dst.YAML(p1.ID)
	if err != nil || string(yamlBytes) != "mode: rule\n" {
		t.Fatalf("restored yaml = %q, %v", yamlBytes, err)
	}
}

func TestImportRejectsGarbage(t *testing.T) {
	st, _ := profile.NewStore(t.TempDir())
	if _, _, err := Import([]byte("not json"), st); err == nil {
		t.Fatal("import of garbage succeeded")
	}
	if _, _, err := Import([]byte(`{"version":99,"profiles":[]}`), st); err == nil {
		t.Fatal("import of a newer version succeeded")
	}
}
