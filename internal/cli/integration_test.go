package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func configure(t *testing.T, h http.HandlerFunc) {
	t.Helper()
	s := httptest.NewTLSServer(h)
	t.Cleanup(s.Close)
	t.Setenv("UNIFI_URL", s.URL+"/")
	t.Setenv("UNIFI_USERNAME", "local")
	t.Setenv("UNIFI_PASSWORD", "secret")
}

func TestLifecycle(t *testing.T) {
	const path = "/proxy/network/api/s/lab/rest/portforward"
	var rule map[string]json.RawMessage
	configure(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/auth/login" {
			var auth map[string]string
			if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&auth) != nil || auth["username"] != "local" || auth["password"] != "secret" {
				t.Error("bad login")
			}
			http.SetCookie(w, &http.Cookie{Name: "TOKEN", Value: "session", Path: "/", Secure: true})
			w.Header().Set("X-CSRF-Token", "first")
			fmt.Fprint(w, `{"id":"admin"}`)
			return
		}
		cookie, err := r.Cookie("TOKEN")
		if err != nil || cookie.Value != "session" {
			t.Error("missing auth")
		}
		want := "first"
		if r.Method == "PUT" {
			want = "rotated"
		}
		if r.Header.Get("X-CSRF-Token") != want {
			t.Error("wrong csrf")
		}
		w.Header().Set("X-CSRF-Token", "rotated")
		switch r.Method + " " + r.URL.Path {
		case "GET " + path:
		case "POST " + path, "PUT " + path + "/abc":
			var body map[string]json.RawMessage
			if r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(r.Body).Decode(&body) != nil {
				t.Error("invalid body")
				http.Error(w, "bad", 400)
				return
			}
			if r.Method == "POST" {
				if string(body["fwd"]) != `"10.0.0.8"` || string(body["proto"]) != `"udp"` {
					t.Error("wrong create fields")
				}
				body["_id"] = json.RawMessage(`"abc"`)
				body["extra"] = json.RawMessage(`9007199254740993`)
			} else if string(body["extra"]) != "9007199254740993" || string(body["src"]) != `"192.0.2.1"` {
				t.Error("lost fields")
			}
			rule = body
		case "DELETE " + path + "/abc":
			rule = nil
			w.WriteHeader(204)
			return
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		data := []map[string]json.RawMessage{}
		if rule != nil {
			data = append(data, rule)
		}
		json.NewEncoder(w).Encode(map[string]any{"meta": map[string]string{"rc": "ok"}, "data": data})
	})
	for _, tc := range []struct{ args, want string }{
		{"list", "[]"},
		{"create --name game --port 3000 --to 10.0.0.8 --to-port 3001 --protocol udp --source 192.0.2.1", `"enabled": false`},
		{"get --id abc", `"_id": "abc"`},
		{"enable --id abc", `"enabled": true`},
		{"update --id abc --port 4000", `"dst_port": "4000"`},
		{"disable --id abc", `"enabled": false`},
		{"delete --id abc --yes", "[]"},
		{"list", "[]"},
	} {
		var out bytes.Buffer
		err := Run(context.Background(), strings.Fields("--insecure --site lab port-forward "+tc.args), &out, io.Discard)
		if err != nil || !json.Valid(out.Bytes()) || !strings.Contains(out.String(), tc.want) {
			t.Fatalf("%s: %v %s", tc.args, err, out.String())
		}
	}
}

func TestStandaloneErrors(t *testing.T) {
	for _, tc := range []struct {
		status     int
		body, want string
	}{
		{403, "secret", "HTTP 403"}, {200, `{"meta":{"rc":"error","msg":"denied"}}`, "denied"}, {200, "html", "invalid"}, {200, `{"meta":{"rc":"ok"},"data":null}`, "array"}, {200, `{"meta":{"rc":"ok"},"data":[]}`, "not found"},
	} {
		configure(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/api/login":
				http.SetCookie(w, &http.Cookie{Name: "unifises", Value: "session", Path: "/"})
				fmt.Fprint(w, `{"meta":{"rc":"ok"}}`)
			case "/api/s/default/rest/portforward":
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			default:
				t.Error(r.URL.Path)
				http.NotFound(w, r)
			}
		})
		err := Run(context.Background(), strings.Fields("--standalone --insecure port-forward get --id x"), io.Discard, io.Discard)
		if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "secret") {
			t.Errorf("expected %s, got %v", tc.want, err)
		}
	}
}
