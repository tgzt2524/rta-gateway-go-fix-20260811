package registry

import (
	"path/filepath"
	"strings"
	"testing"

	"rta-gateway/internal/config"
)

func TestValidateRoutesAllowsSupportedAdapters(t *testing.T) {
	registry := New()
	routes := []config.RouteConfig{
		{Name: "supported", ChannelAdapter: "qtt", CustomerAdapter: "weibo", CustomerConfig: map[string]interface{}{"rta_id": "rta-1", "token": "token-1"}},
		{Name: "disabled legacy", ChannelAdapter: "missing-channel", CustomerAdapter: "missing-customer", Enabled: boolPtr(false)},
	}
	if err := registry.ValidateRoutes(routes); err != nil {
		t.Fatalf("ValidateRoutes returned error: %v", err)
	}
}

func TestValidateRoutesRejectsUnknownEnabledAdapters(t *testing.T) {
	registry := New()
	err := registry.ValidateRoutes([]config.RouteConfig{{
		Name:            "legacy-route",
		ChannelAdapter:  "jicheng",
		CustomerAdapter: "yyocpx",
	}})
	if err == nil {
		t.Fatal("ValidateRoutes returned nil error")
	}
	if !strings.Contains(err.Error(), "legacy-route") || !strings.Contains(err.Error(), "jicheng") || !strings.Contains(err.Error(), "yyocpx") {
		t.Fatalf("unexpected validation error: %v", err)
	}
}

func TestRepositoryRoutesValidateAfterDisablingLegacyAdapters(t *testing.T) {
	t.Setenv("WEIBO_TOKEN_200072", "test-token-200072")
	t.Setenv("WEIBO_TOKEN_200034", "test-token-200034")
	cfg, err := config.Load(filepath.Join("..", "..", "configs", "routes.yaml"))
	if err != nil {
		t.Fatalf("config.Load returned error: %v", err)
	}
	if err := New().ValidateRoutes(cfg.Routes); err != nil {
		t.Fatalf("repository routes failed validation: %v", err)
	}
}

func boolPtr(value bool) *bool {
	return &value
}
