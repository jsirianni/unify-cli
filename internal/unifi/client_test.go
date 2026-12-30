package unifi

import (
	"context"
	"testing"
)

func TestConfigValidation(t *testing.T) {
	for _, cfg := range []Config{
		{URL: "http://controller"}, {URL: "https://user:pass@controller"}, {URL: "https://controller/path"}, {URL: "https://controller"}, {URL: "https://controller", Username: "test", Password: "test", Site: "../other"},
	} {
		if _, err := Login(context.Background(), cfg); err == nil {
			t.Error("invalid config accepted")
		}
	}
}

func TestRejectInvalidIDsBeforeRequest(t *testing.T) {
	api := PortForwards{}
	for _, id := range []string{"", "..", "a/b", "x?y", "%2e"} {
		if _, err := api.Delete(context.Background(), id); err == nil {
			t.Error(id)
		}
		if _, err := api.Get(context.Background(), id); err == nil {
			t.Error(id)
		}
	}
}
