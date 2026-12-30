package cli

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestHelpAndErrorsWithoutCredentials(t *testing.T) {
	t.Setenv("UNIFI_URL", "")
	for _, args := range []string{"", "--help", "port-forward --help", "port-forward update --help"} {
		var help bytes.Buffer
		if err := Run(context.Background(), strings.Fields(args), io.Discard, &help); err != nil || help.Len() == 0 {
			t.Errorf("%q: %v", args, err)
		}
	}
	for _, args := range []string{"--unknown", "unknown", "port-forward delete", "port-forward list"} {
		if err := Run(context.Background(), strings.Fields(args), io.Discard, io.Discard); err == nil {
			t.Error(args)
		}
	}
}

func TestLoginFailure(t *testing.T) {
	for _, status := range []int{200, 302, 401} {
		configure(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/auth/login" {
				t.Error("unexpected request", r.URL.Path)
			}
			w.Header().Set("Location", "/redirected")
			w.WriteHeader(status)
			io.WriteString(w, `{}`)
		})
		err := Run(context.Background(), strings.Fields("--insecure port-forward list"), io.Discard, io.Discard)
		if err == nil || !strings.Contains(err.Error(), "login") {
			t.Errorf("status %d: %v", status, err)
		}
	}
}
