package unifi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// Retain controller-specific fields and number precision during read-modify-write.
type Rule map[string]json.RawMessage

type PortForwards struct{ *Client }

const forwards = "/rest/portforward"

func (c PortForwards) List(ctx context.Context) ([]Rule, error) {
	raw, err := c.request(ctx, "GET", c.root+forwards, nil, false)
	if err != nil {
		return nil, err
	}
	var rules []Rule
	if json.Unmarshal(raw, &rules) != nil || rules == nil {
		return nil, errors.New("expected port forwarding rule array")
	}
	return rules, nil
}

func (c PortForwards) Get(ctx context.Context, id string) (Rule, error) {
	if !identifier.MatchString(id) {
		return nil, errors.New("invalid rule ID")
	}
	rules, err := c.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range rules {
		var key string
		if json.Unmarshal(r["_id"], &key) == nil && key == id {
			return r, nil
		}
	}
	return nil, fmt.Errorf("port forwarding rule %q not found", id)
}

func (c PortForwards) Create(ctx context.Context, rule Rule) (json.RawMessage, error) {
	return c.request(ctx, "POST", c.root+forwards, rule, false)
}

func (c PortForwards) Update(ctx context.Context, id string, changes Rule) (json.RawMessage, error) {
	rule, err := c.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	for k, v := range changes {
		rule[k] = v
	}
	return c.request(ctx, "PUT", c.root+forwards+"/"+id, rule, false)
}

func (c PortForwards) Delete(ctx context.Context, id string) (json.RawMessage, error) {
	if !identifier.MatchString(id) {
		return nil, errors.New("invalid rule ID")
	}
	return c.request(ctx, "DELETE", c.root+forwards+"/"+id, nil, false)
}
