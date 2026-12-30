package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/jsirianni/unify-cli/internal/unifi"
)

func invoke(t *testing.T, command string, status int) string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	got := Execute(context.Background(), strings.Fields(command), &stdout, &stderr)
	if got != status {
		t.Fatalf("%s: got %d, want %d: %s %s", command, got, status, &stdout, &stderr)
	}
	if status != 0 {
		if stdout.Len() != 0 || !json.Valid(stderr.Bytes()) {
			t.Fatalf("invalid diagnostic: %s / %s", &stdout, &stderr)
		}
		return stderr.String()
	}
	if stderr.Len() != 0 || stdout.Len() == 0 {
		t.Fatalf("%s: %s %s", command, &stdout, &stderr)
	}
	return stdout.String()
}

func TestDiscovery(t *testing.T) {
	t.Setenv("UNIFI_URL", "")
	for _, cmd := range append([]string{"schema", "schema auth", "schema auth status", "schema port-forward"}, "schema port-forward apply") {
		if !json.Valid([]byte(invoke(t, cmd, 0))) {
			t.Error(cmd)
		}
	}
	for _, action := range actions {
		var doc struct {
			Command  string
			Mutating bool
			Flags    []struct{ Name string }
		}
		if json.Unmarshal([]byte(invoke(t, "schema port-forward "+action, 0)), &doc) != nil || doc.Command != "port-forward "+action || doc.Mutating != mutating(action) || len(doc.Flags) == 0 {
			t.Error(action)
		}
	}
	for _, cmd := range []string{"--bad", "--output xml auth status", "auth", "schema bogus", "schema auth wrong", "schema port-forward unknown", "schema auth status extra", "port-forward list --fields a,,b", "port-forward apply --file x --name a", "port-forward delete --id abc", "port-forward apply", "--profile ../bad auth status", "auth status"} {
		if !strings.Contains(invoke(t, cmd, 2), "invalid_arguments") {
			t.Error(cmd)
		}
	}
}

func TestAutomation(t *testing.T) {
	var mu sync.Mutex
	var rules []unifi.Rule
	writes := 0
	configure(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/auth/login" {
			http.SetCookie(w, &http.Cookie{Name: "TOKEN", Value: "ok", Path: "/"})
			fmt.Fprint(w, "{}")
			return
		}
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case "GET":
		case "POST", "PUT":
			writes++
			var rule unifi.Rule
			if err := json.NewDecoder(r.Body).Decode(&rule); err != nil {
				t.Error(err)
				return
			}
			if r.Method == "POST" {
				rule["_id"] = json.RawMessage(`"abc"`)
				rules = append(rules, rule)
			} else {
				if !strings.HasSuffix(r.URL.Path, "/abc") || string(rule["src"]) != `"192.0.2.1"` || string(rule["enabled"]) != "true" {
					t.Error("wrong update", rule)
				}
				rules[0] = rule
			}
		default:
			t.Error("unexpected write", r.Method)
		}
		fmt.Fprint(w, `{"meta":{"rc":"ok"},"data":`)
		if rules == nil {
			fmt.Fprint(w, "[]")
		} else {
			json.NewEncoder(w).Encode(rules)
		}
		fmt.Fprint(w, "}")
	})
	for _, k := range []string{"URL", "USERNAME", "PASSWORD"} {
		t.Setenv("UNIFI_LAB_"+k, os.Getenv("UNIFI_"+k))
	}
	t.Setenv("UNIFI_PASSWORD", "")
	const prefix = "--profile lab --insecure "
	const pf = prefix + "port-forward "
	const desired = "--name test --port 88 --to 10.0.0.1 --to-port 80"
	if result := invoke(t, prefix+"auth status", 0); !strings.Contains(result, "authenticated") || strings.Contains(result, "secret") {
		t.Error(result)
	}
	for _, tc := range []struct {
		cmd, want string
		count     int
	}{
		{"apply " + desired + " --dry-run", "created", 0},
		{"create " + desired + " --dry-run", "created", 0},
		{"apply " + desired + " --source 192.0.2.1 --enabled", "created", 1},
		{"apply " + desired, "unchanged", 1},
		{"list --enabled=false", "[]", 1},
		{"list --name test --enabled --port 88 --fields _id,name", `"_id": "abc"`, 1},
		{"update --id abc --port 89 --dry-run", "updated", 1},
		{"disable --id abc --dry-run", "updated", 1},
		{"enable --id abc --dry-run", "unchanged", 1},
		{"delete --id abc --dry-run", "deleted", 1},
		{"apply " + desired + " --protocol udp --dry-run", "updated", 1},
		{"apply " + desired + " --protocol udp", "updated", 2},
		{"apply " + desired + " --protocol udp", "unchanged", 2},
	} {
		out := invoke(t, pf+tc.cmd, 0)
		mu.Lock()
		n := writes
		mu.Unlock()
		if !strings.Contains(out, tc.want) || n != tc.count || strings.Contains(tc.cmd, "--fields") && strings.Contains(out, "enabled") {
			t.Fatalf("%s: %s writes %d", tc.cmd, out, n)
		}
	}
	if out := invoke(t, "--output table "+pf+"list --fields name,_id", 0); !strings.Contains(out, "test") || strings.Contains(out, "enabled") {
		t.Error(out)
	}
	mu.Lock()
	rules = append(rules, rules[0])
	mu.Unlock()
	invoke(t, pf+"apply "+desired, 5)
	invoke(t, pf+"get --id nope", 4)
	mu.Lock()
	defer mu.Unlock()
	if writes != 2 {
		t.Error(writes)
	}
}

func TestBatch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rules.json")
	const rule = `{"name":"web server","port":"443","to":"10.0.0.1","to-port":"80","enabled":false}`
	for _, bad := range []string{"[]", "oops", "[{}]", "[" + rule + "," + rule + "]", `[{"file":"recursive"}]`, `[{"enabled":"true"}]`, `[{"port":123}]`} {
		if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := readBatch(path); err == nil {
			t.Error(bad)
		}
	}
	if err := os.WriteFile(path, []byte("["+rule+","+strings.Replace(rule, "web server", "second", 1)+"]"), 0600); err != nil {
		t.Fatal(err)
	}
	op, err := parseForward([]string{"apply", "--file", path, "--dry-run"}, &bytes.Buffer{})
	if err != nil || len(op.batch) != 2 || string(op.batch[0]["name"]) != `"web server"` {
		t.Fatal(op, err)
	}
}

func TestHTTPExitCodes(t *testing.T) {
	for status, want := range map[int]int{401: 3, 403: 7, 404: 4, 409: 5, 500: 8} {
		configure(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) })
		invoke(t, "--insecure auth status", want)
	}
}
func TestBatchPreflightAndWrites(t *testing.T) {
	const input = `[{"name":"one","port":"123","to":"10.0.0.1","to-port":"456"},{"name":"two","port":"456","to":"10.0.0.1","to-port":"456"}]`
	path := filepath.Join(t.TempDir(), "batch.json")
	if err := os.WriteFile(path, []byte(input), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		data           string
		status, writes int
	}{
		{`[{"_id":"a","name":"two"},{"_id":"b","name":"two"}]`, 5, 0},
		{"[]", 0, 2},
	} {
		var mu sync.Mutex
		writes := 0
		configure(t, func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.URL.Path == "/api/auth/login":
				http.SetCookie(w, &http.Cookie{Name: "TOKEN", Value: "ok", Path: "/"})
				fmt.Fprint(w, "{}")
			case r.Method == "GET":
				fmt.Fprintf(w, `{"meta":{"rc":"ok"},"data":%s}`, tc.data)
			case r.Method == "POST":
				mu.Lock()
				writes++
				mu.Unlock()
				w.WriteHeader(204)
			default:
				t.Error(r.Method)
			}
		})
		var out, diag bytes.Buffer
		status := Execute(context.Background(), []string{"--insecure", "port-forward", "apply", "--file", path}, &out, &diag)
		mu.Lock()
		got := writes
		mu.Unlock()
		if status != tc.status || got != tc.writes {
			t.Fatalf("status %d, writes %d: %s", status, got, &diag)
		}
		if status == 0 && strings.Count(out.String(), `"created"`) != 2 {
			t.Error(&out)
		}
	}
}
