package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/jsirianni/unify-cli/internal/unifi"
)

func Run(ctx context.Context, args []string, out, stderr io.Writer) error {
	var cfg unifi.Config
	var profile, format string
	var help bytes.Buffer
	fs := flag.NewFlagSet("unify-cli", flag.ContinueOnError)
	fs.SetOutput(&help)
	fs.StringVar(&profile, "profile", "", "select UNIFI_<PROFILE>_* environment")
	fs.StringVar(&format, "output", "json", "json or table")
	fs.StringVar(&cfg.Site, "site", "default", "UniFi site short name")
	fs.BoolVar(&cfg.Standalone, "standalone", false, "use standalone Network controller paths")
	fs.BoolVar(&cfg.Insecure, "insecure", false, "skip TLS certificate verification (unsafe)")
	fs.Usage = func() {
		fmt.Fprintln(&help, "Usage: unify-cli [options] {schema [resource [action]] | auth status | port-forward <action> [flags]}")
		fmt.Fprintln(&help, "Set UNIFI_URL, UNIFI_USERNAME and UNIFI_PASSWORD.")
		fs.PrintDefaults()
		fmt.Fprintln(&help, forwardHelp)
	}
	showHelp := func() error { _, err := io.Copy(stderr, &help); return err }
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return showHelp()
		}
		return usageError{err}
	}
	if fs.NArg() == 0 {
		fs.Usage()
		return showHelp()
	}
	if format != "json" && format != "table" {
		return invalid("expected --output json or table")
	}
	var op forwardOp
	switch fs.Arg(0) {
	case "schema":
		result, err := schema(fs, fs.Args()[1:])
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(result)
	case "auth":
		if fs.NArg() != 2 || fs.Arg(1) != "status" {
			return invalid("expected auth status")
		}
	case "port-forward":
		var err error
		op, err = parseForward(fs.Args()[1:], &help)
		if errors.Is(err, flag.ErrHelp) {
			return showHelp()
		}
		if err != nil {
			return usageError{err}
		}
	default:
		return invalid("unknown resource %q (see --help)", fs.Arg(0))
	}
	prefix := "UNIFI_"
	if profile != "" {
		if !unifi.ValidID(profile) || strings.Contains(profile, "-") {
			return invalid("invalid profile")
		}
		prefix += strings.ToUpper(profile) + "_"
	}
	cfg.URL = os.Getenv(prefix + "URL")
	cfg.Username = os.Getenv(prefix + "USERNAME")
	cfg.Password = os.Getenv(prefix + "PASSWORD")
	client, err := unifi.Login(ctx, cfg)
	if err != nil {
		return fmt.Errorf("%s environment: %w", prefix, err)
	}
	var result any
	if fs.Arg(0) == "auth" {
		result = map[string]any{"authenticated": true, "profile": profile, "site": cfg.Site, "controller": cfg.URL}
	} else {
		result, err = op.run(ctx, unifi.PortForwards{Client: client})
		if err != nil {
			return err
		}
	}
	if format == "table" {
		return table(out, result, op.fields)
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(result)
}
