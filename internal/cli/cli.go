package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/jsirianni/unify-cli/internal/unifi"
)

func Run(ctx context.Context, args []string, out, stderr io.Writer) error {
	cfg := unifi.Config{URL: os.Getenv("UNIFI_URL"), Username: os.Getenv("UNIFI_USERNAME"), Password: os.Getenv("UNIFI_PASSWORD")}
	fs := flag.NewFlagSet("unify-cli", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&cfg.Site, "site", "default", "UniFi site short name")
	fs.BoolVar(&cfg.Standalone, "standalone", false, "use standalone Network controller paths")
	fs.BoolVar(&cfg.Insecure, "insecure", false, "skip TLS certificate verification (unsafe)")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: unify-cli [options] port-forward <action> [flags]")
		fmt.Fprintln(stderr, "Set UNIFI_URL, UNIFI_USERNAME and UNIFI_PASSWORD.")
		fs.PrintDefaults()
		fmt.Fprintln(stderr, forwardHelp)
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() == 0 {
		fs.Usage()
		return nil
	}
	switch fs.Arg(0) {
	case "port-forward":
		op, err := parseForward(fs.Args()[1:], stderr)
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		if err != nil {
			return err
		}
		client, err := unifi.Login(ctx, cfg)
		if err != nil {
			return err
		}
		result, err := op.run(ctx, unifi.PortForwards{Client: client})
		if err != nil {
			return err
		}
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(result)
	default:
		return fmt.Errorf("unknown resource %q (see --help)", fs.Arg(0))
	}
}
