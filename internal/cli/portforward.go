package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/netip"
	"strconv"
	"strings"

	"github.com/jsirianni/unify-cli/internal/unifi"
)

const forwardHelp = `Actions:
  list
  get --id ID
  create --name NAME --port PORT --to IPv4 --to-port PORT [options]
  update --id ID [options]
  enable | disable --id ID
  delete --id ID --yes
Use port-forward <action> --help for options. New rules default to disabled.`

type forwardOp struct {
	action, id string
	changes    unifi.Rule
}

func (op forwardOp) run(ctx context.Context, api unifi.PortForwards) (any, error) {
	switch op.action {
	case "list":
		return api.List(ctx)
	case "get":
		return api.Get(ctx, op.id)
	case "create":
		return api.Create(ctx, op.changes)
	case "delete":
		return api.Delete(ctx, op.id)
	default:
		return api.Update(ctx, op.id, op.changes)
	}
}

func parseForward(args []string, w io.Writer) (forwardOp, error) {
	op := forwardOp{changes: unifi.Rule{}}
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(w, forwardHelp)
		return op, flag.ErrHelp
	}
	op.action = args[0]
	fs := flag.NewFlagSet("port-forward "+op.action, flag.ContinueOnError)
	fs.SetOutput(w)
	var yes, enabled, log bool
	var name, port, to, target, protocol, source, wan string
	switch op.action {
	case "get", "delete", "enable", "disable", "update":
		fs.StringVar(&op.id, "id", "", "rule _id")
	case "list", "create":
	default:
		return op, fmt.Errorf("unknown port-forward action %q", op.action)
	}
	if op.action == "delete" {
		fs.BoolVar(&yes, "yes", false, "confirm deletion")
	}
	create := op.action == "create"
	if create || op.action == "update" {
		fs.StringVar(&name, "name", "", "rule name")
		fs.StringVar(&port, "port", "", "external port")
		fs.StringVar(&to, "to", "", "destination IPv4 address")
		fs.StringVar(&target, "to-port", "", "internal port")
		fs.StringVar(&protocol, "protocol", "tcp", "tcp, udp or tcp_udp")
		fs.StringVar(&source, "source", "any", "any, IPv4 address or IPv4 CIDR")
		fs.StringVar(&wan, "interface", "wan", "wan, wan2 or both")
		fs.BoolVar(&log, "log", false, "log matching packets")
		fs.BoolVar(&enabled, "enabled", false, "enable the rule")
	}
	if err := fs.Parse(args[1:]); err != nil {
		return op, err
	}
	if fs.NArg() > 0 {
		return op, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if fs.Lookup("id") != nil && strings.TrimSpace(op.id) == "" {
		return op, errors.New("--id is required")
	}
	if op.action == "delete" && !yes {
		return op, errors.New("deletion requires --yes")
	}
	if op.action == "enable" || op.action == "disable" {
		op.changes["enabled"] = json.RawMessage(strconv.FormatBool(op.action == "enable"))
	}
	if !create && op.action != "update" {
		return op, nil
	}

	// On updates even explicit false must be distinguished from an omitted flag.
	seen := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { seen[f.Name] = true })
	for _, field := range []struct {
		flag, key string
		value     any
	}{
		{"name", "name", name}, {"port", "dst_port", port}, {"to", "fwd", to}, {"to-port", "fwd_port", target},
		{"protocol", "proto", protocol}, {"source", "src", source}, {"interface", "pfwd_interface", wan}, {"log", "log", log}, {"enabled", "enabled", enabled},
	} {
		if !create && !seen[field.flag] {
			continue
		}
		if s, ok := field.value.(string); ok && !validField(field.flag, s) {
			return op, fmt.Errorf("missing or invalid --%s", field.flag)
		}
		op.changes[field.key], _ = json.Marshal(field.value)
	}
	if len(op.changes) == 0 {
		return op, errors.New("update requires at least one change")
	}
	return op, nil
}

func validField(key, s string) bool {
	switch key {
	case "name":
		return strings.TrimSpace(s) != ""
	case "port", "to-port":
		p, err := strconv.ParseUint(s, 10, 16)
		return err == nil && p > 0 && s == strconv.FormatUint(p, 10)
	case "protocol":
		return s == "tcp" || s == "udp" || s == "tcp_udp"
	case "interface":
		return s == "wan" || s == "wan2" || s == "both"
	case "source":
		if s == "any" {
			return true
		}
		if p, err := netip.ParsePrefix(s); err == nil {
			return p.Addr().Is4() && p == p.Masked()
		}
		fallthrough
	case "to":
		ip, err := netip.ParseAddr(s)
		return err == nil && ip.Is4() && ip.IsGlobalUnicast()
	}
	return false
}
