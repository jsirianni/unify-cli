package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"reflect"
	"sort"

	"github.com/jsirianni/unify-cli/internal/unifi"
)

func required(k string) bool { return k == "name" || k == "port" || k == "to" || k == "to-port" }

func value(raw json.RawMessage) any {
	var v any
	json.Unmarshal(raw, &v)
	return v
}

func (op forwardOp) selectRules(rules []unifi.Rule) []unifi.Rule {
	result := []unifi.Rule{}
next:
	for _, rule := range rules {
		for k, want := range op.changes {
			if !reflect.DeepEqual(value(rule[k]), value(want)) {
				continue next
			}
		}
		if len(op.fields) > 0 {
			row := unifi.Rule{}
			for _, k := range op.fields {
				row[k] = rule[k]
			}
			rule = row
		}
		result = append(result, rule)
	}
	return result
}

// Convert file entries to the same validated options used for one apply.
func readBatch(path string) ([]unifi.Rule, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var rows []map[string]any
	if json.Unmarshal(b, &rows) != nil || len(rows) == 0 {
		return nil, errors.New("expected a nonempty JSON array of rule objects")
	}
	var rules []unifi.Rule
	names := map[string]bool{}
	for i, row := range rows {
		args := []string{"apply"}
		var keys []string
		for k := range row {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			switch k {
			case "enabled", "log":
				if _, ok := row[k].(bool); !ok {
					return nil, fmt.Errorf("rule %d: expected boolean for %s", i+1, k)
				}
			case "name", "port", "to", "to-port", "interface", "source", "protocol":
				if _, ok := row[k].(string); !ok {
					return nil, fmt.Errorf("rule %d: expected string for %s", i+1, k)
				}
			default:
				return nil, fmt.Errorf("rule %d: unsupported key %q", i+1, k)
			}
			args = append(args, fmt.Sprintf("--%s=%v", k, row[k]))
		}
		op, err := parseForward(args, io.Discard)
		if err != nil {
			return nil, fmt.Errorf("rule %d: %w", i+1, err)
		}
		name := row["name"].(string)
		if names[name] {
			return nil, fmt.Errorf("duplicate name %q in file", name)
		}
		names[name] = true
		rules = append(rules, op.changes)
	}
	return rules, nil
}

type change struct {
	Before json.RawMessage `json:"before"`
	After  json.RawMessage `json:"after"`
}
type plan struct {
	Action           string            `json:"action"`
	ID               string            `json:"id,omitempty"`
	Name             string            `json:"name,omitempty"`
	Dry              bool              `json:"dry_run"`
	Changed          bool              `json:"changed"`
	Changes          map[string]change `json:"changes"`
	current, desired unifi.Rule
}

func (op forwardOp) prepare(rules []unifi.Rule, desired unifi.Rule) (plan, error) {
	p := plan{ID: op.id, Dry: op.dry, Changes: map[string]change{}, desired: desired}
	p.Name, _ = value(desired["name"]).(string)
	if op.action != "create" {
		for _, r := range rules {
			id, _ := value(r["_id"]).(string)
			match := id == op.id
			if op.action == "apply" {
				match = value(r["name"]) == p.Name
			}
			if !match {
				continue
			}
			if p.current != nil {
				return p, fmt.Errorf("%w: %q", unifi.ErrConflict, p.Name)
			}
			if !unifi.ValidID(id) {
				return p, errors.New("controller returned invalid rule ID")
			}
			p.current = r
			p.ID = id
		}
	}
	switch {
	case p.current == nil:
		if op.action != "apply" && op.action != "create" {
			return p, unifi.ErrNotFound
		}
		p.Action = "created"
		p.desired = unifi.Rule{}
		for key, v := range map[string]any{"proto": defaultProtocol, "src": defaultSource, "pfwd_interface": defaultWAN, "enabled": false, "log": false} {
			p.desired[key], _ = json.Marshal(v)
		}
		maps.Copy(p.desired, desired)
	case op.action == "delete":
		p.Action = "deleted"
		p.desired = unifi.Rule{}
		for k := range p.current {
			p.desired[k] = nil
		}
	default:
		p.Action = "updated"
	}
	for k, v := range p.desired {
		if !reflect.DeepEqual(value(p.current[k]), value(v)) {
			p.Changes[k] = change{p.current[k], v}
		}
	}
	p.Changed = len(p.Changes) > 0
	if !p.Changed {
		p.Action = "unchanged"
	}
	return p, nil
}

func (op forwardOp) plan(ctx context.Context, api unifi.PortForwards) (any, error) {
	var rules []unifi.Rule
	if op.action != "create" {
		var err error
		rules, err = api.List(ctx)
		if err != nil {
			return nil, err
		}
	}
	batch := op.batch
	if batch == nil {
		batch = []unifi.Rule{op.changes}
	}
	plans := make([]plan, len(batch))
	for i, d := range batch {
		p, err := op.prepare(rules, d)
		if err != nil {
			return nil, err
		}
		plans[i] = p
	}
	if !op.dry {
		for i := range plans {
			p := &plans[i]
			var err error
			switch p.Action {
			case "created":
				var raw json.RawMessage
				raw, err = api.Create(ctx, p.desired)
				var created []struct {
					ID string `json:"_id"`
				}
				if json.Unmarshal(raw, &created) == nil && len(created) == 1 {
					p.ID = created[0].ID
				}
			case "updated":
				_, err = api.Replace(ctx, p.ID, p.current, p.desired)
			}
			if err != nil {
				return nil, fmt.Errorf("apply %q (earlier changes may have succeeded): %w", p.Name, err)
			}
		}
	}
	if op.batch == nil {
		return plans[0], nil
	}
	return plans, nil
}
