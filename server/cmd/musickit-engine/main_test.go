package main

import (
	"os"
	"testing"
)

func TestLoadConfigStorefrontAndBadYAML(t *testing.T) {
	prev := Config
	defer func() { Config = prev }()
	t.Chdir(t.TempDir())
	if err := loadConfig(); err == nil {
		t.Fatal("a missing config.yaml must be reported")
	}
	for content, want := range map[string]string{"storefront: gb\n": "gb", "storefront: britain\n": "us", "{}\n": "us"} {
		Config.Storefront = ""
		os.WriteFile("config.yaml", []byte(content), 0o600)
		if err := loadConfig(); err != nil || Config.Storefront != want {
			t.Errorf("%q: storefront %q, %v", content, Config.Storefront, err)
		}
	}
	os.WriteFile("config.yaml", []byte("storefront: [\n"), 0o600)
	if err := loadConfig(); err == nil {
		t.Error("invalid YAML accepted")
	}
}
