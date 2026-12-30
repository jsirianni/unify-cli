package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/jsirianni/unify-cli/internal/unifi"
)

type usageError struct{ error }

func invalid(format string, a ...any) error { return usageError{fmt.Errorf(format, a...)} }

func classify(err error) (int, string) {
	var usage usageError
	var httpErr *unifi.HTTPError
	var network net.Error
	switch {
	case errors.As(err, &usage), errors.Is(err, unifi.ErrConfig):
		return 2, "invalid_arguments"
	case errors.Is(err, unifi.ErrAuth):
		return 3, "authentication"
	case errors.Is(err, unifi.ErrNotFound):
		return 4, "not_found"
	case errors.Is(err, unifi.ErrConflict):
		return 5, "conflict"
	case errors.As(err, &network):
		return 6, "connection"
	case errors.As(err, &httpErr):
		switch httpErr.Status {
		case 401:
			return 3, "authentication"
		case 403:
			return 7, "permission_denied"
		case 404:
			return 4, "not_found"
		case 409:
			return 5, "conflict"
		}
	case errors.Is(err, context.Canceled), errors.Is(err, io.ErrShortWrite):
		return 1, "unexpected"
	}
	return 8, "api_error"
}

// Execute is the process boundary. Keep diagnostics separate from results.
func Execute(ctx context.Context, args []string, out, stderr io.Writer) int {
	err := Run(ctx, args, out, stderr)
	if err == nil {
		return 0
	}
	status, code := classify(err)
	json.NewEncoder(stderr).Encode(map[string]any{"error": map[string]any{"code": code, "message": err.Error(), "retryable": false}})
	return status
}

func table(out io.Writer, result any, fields []string) error {
	b, err := json.Marshal(result)
	if err != nil {
		return err
	}
	if b[0] != '[' {
		b = append(append([]byte{'['}, b...), ']')
	}
	var rows []unifi.Rule
	if err := json.Unmarshal(b, &rows); err != nil {
		return err
	}
	if len(fields) == 0 {
		keys := map[string]bool{}
		for _, row := range rows {
			for k := range row {
				keys[k] = true
			}
		}
		for k := range keys {
			fields = append(fields, k)
		}
		sort.Strings(fields)
	}
	if len(fields) == 0 {
		return nil
	}
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, strings.Join(fields, "\t"))
	for _, row := range rows {
		cells := make([]string, len(fields))
		for i, k := range fields {
			cells[i] = string(row[k])
		}
		fmt.Fprintln(w, strings.Join(cells, "\t"))
	}
	return w.Flush()
}
