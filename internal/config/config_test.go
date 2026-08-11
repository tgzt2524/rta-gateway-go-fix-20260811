package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadExpandsEnvironmentVariables(t *testing.T) {
	t.Setenv("TEST_ROUTE_TOKEN", "secret-from-env")
	path := filepath.Join(t.TempDir(), "routes.yaml")
	content := []byte("routes:\n  - name: test\n    channel_path: /test\n    channel_adapter: qtt\n    customer_adapter: weibo\n    customer_config:\n      token: ${TEST_ROUTE_TOKEN}\n")
	if err := os.WriteFile(path, content, 0600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if got := cfg.Routes[0].CustomerConfig["token"]; got != "secret-from-env" {
		t.Fatalf("token = %v, want secret-from-env", got)
	}
}
