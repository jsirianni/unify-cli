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
  list [filters] [--fields _id,name]
  get --id ID
  create --name NAME --port PORT --to IPv4 --to-port PORT [options]
  apply --name NAME --port PORT --to IPv4 --to-port PORT [options] | --file PATH
  update --id ID [options]
  enable | disable --id ID
  delete --id ID --yes
All mutations support --dry-run. Use port-forward <action> --help for options. New rules default to disabled.`

type forwardOp struct {
	action, id string
	changes    unifi.Rule
	dry        bool
	fields     []string
	file       string
	batch      []unifi.Rule
}

func (op forwardOp) run(ctx context.Context, api unifi.PortForwards) (any, error) {
	if op.dry || op.action == "apply" {
		return op.plan(ctx, api)
	}
	switch op.action {
	case "list":
		rules, err := api.List(ctx)
		if err != nil {
			return nil, err
		}
		return op.selectRules(rules), nil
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

const (
	defaultProtocol = "tcp"
	defaultSource   = "any"
	defaultWAN      = "wan"
)

var actions = []string{"list", "get", "create", "update", "enable", "disable", "delete", "apply"}

func mutating(action string) bool { return action != "list" && action != "get" }

type forwardFlags struct {
	yes, enabled, log                                     bool
	name, port, to, target, protocol, source, wan, fields string
}

func (f *forwardFlags) register(op *forwardOp, w io.Writer) (*flag.FlagSet, error) {
	fs := flag.NewFlagSet("port-forward "+op.action, flag.ContinueOnError)
	fs.SetOutput(w)
	switch op.action {
	case "get", "delete", "enable", "disable", "update":
		fs.StringVar(&op.id, "id", "", "rule _id")
	case "apply":
		fs.StringVar(&op.file, "file", "", "JSON array of desired rules")
	case "list":
		fs.StringVar(&f.fields, "fields", "", "comma-separated controller fields")
	case "create":
	default:
		return nil, fmt.Errorf("unknown port-forward action %q", op.action)
	}
	if mutating(op.action) {
		fs.BoolVar(&op.dry, "dry-run", false, "preview without writing rules")
	}
	if op.action == "delete" {
		fs.BoolVar(&f.yes, "yes", false, "confirm deletion")
	}
	if op.action == "create" || op.action == "update" || op.action == "list" || op.action == "apply" {
		fs.StringVar(&f.name, "name", "", "rule name")
		fs.StringVar(&f.port, "port", "", "external port")
		fs.StringVar(&f.to, "to", "", "destination IPv4 address")
		fs.StringVar(&f.target, "to-port", "", "internal port")
		fs.StringVar(&f.protocol, "protocol", defaultProtocol, "tcp, udp or tcp_udp")
		fs.StringVar(&f.source, "source", defaultSource, "any, IPv4 address or IPv4 CIDR")
		fs.StringVar(&f.wan, "interface", defaultWAN, "wan, wan2 or both")
		fs.BoolVar(&f.log, "log", false, "log matching packets")
		fs.BoolVar(&f.enabled, "enabled", false, "rule enabled state")
	}
	return fs, nil
}

func parseForward(args []string, w io.Writer) (forwardOp, error) {
	op := forwardOp{changes: unifi.Rule{}}
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(w, forwardHelp)
		return op, flag.ErrHelp
	}
	op.action = args[0]
	var f forwardFlags
	fs, err := f.register(&op, w)
	if err != nil {
		return op, err
	}
	create := op.action == "create"
	if err := fs.Parse(args[1:]); err != nil {
		return op, err
	}
	if fs.NArg() > 0 {
		return op, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if fs.Lookup("id") != nil && !unifi.ValidID(op.id) {
		return op, errors.New("--id is required")
	}
	if op.action == "delete" && !f.yes && !op.dry {
		return op, errors.New("deletion requires --yes")
	}
	if op.action == "enable" || op.action == "disable" {
		op.changes["enabled"] = json.RawMessage(strconv.FormatBool(op.action == "enable"))
	}
	if fs.Lookup("name") == nil {
		return op, nil
	}

	// On updates even explicit false must be distinguished from an omitted flag.
	seen := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { seen[f.Name] = true })
	if seen["file"] {
		if op.file == "" || fs.NFlag() > 1 && (!seen["dry-run"] || fs.NFlag() > 2) {
			return op, errors.New("--file only accepts --dry-run alongside it")
		}
		var err error
		op.batch, err = readBatch(op.file)
		return op, err
	}
	if seen["fields"] {
		op.fields = strings.Split(f.fields, ",")
		for _, k := range op.fields {
			if !unifi.ValidID(k) {
				return op, errors.New("invalid --fields")
			}
		}
	}
	for _, field := range []struct {
		flag, key string
		value     any
	}{
		{"name", "name", f.name}, {"port", "dst_port", f.port}, {"to", "fwd", f.to}, {"to-port", "fwd_port", f.target},
		{"protocol", "proto", f.protocol}, {"source", "src", f.source}, {"interface", "pfwd_interface", f.wan}, {"log", "log", f.log}, {"enabled", "enabled", f.enabled},
	} {
		if !create && !seen[field.flag] && !(op.action == "apply" && required(field.flag)) {
			continue
		}
		if s, ok := field.value.(string); ok && !validField(field.flag, s) {
			return op, fmt.Errorf("missing or invalid --%s", field.flag)
		}
		op.changes[field.key], _ = json.Marshal(field.value)
	}
	if op.action == "update" && len(op.changes) == 0 {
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
