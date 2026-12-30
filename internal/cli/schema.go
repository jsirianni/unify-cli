package cli

import (
	"flag"
	"io"
)

func flagsFor(fs *flag.FlagSet, action string) []map[string]any {
	var flags []map[string]any
	fs.VisitAll(func(f *flag.Flag) {
		kind := "string"
		var def any = f.DefValue
		if _, ok := f.Value.(flag.Getter).Get().(bool); ok {
			kind = "boolean"
			def = f.DefValue == "true"
		}
		needed := f.Name == "id" || (action == "create" || action == "apply") && required(f.Name)
		entry := map[string]any{"name": f.Name, "type": kind, "required": needed, "default": def, "description": f.Usage}
		switch f.Name {
		case "protocol":
			entry["enum"] = []string{"tcp", "udp", "tcp_udp"}
		case "interface":
			entry["enum"] = []string{"wan", "wan2", "both"}
		case "output":
			entry["enum"] = []string{"json", "table"}
		}
		flags = append(flags, entry)
	})
	return flags
}
func schema(global *flag.FlagSet, args []string) (any, error) {
	if len(args) == 0 {
		return map[string]any{"resources": []string{"auth", "port-forward"}, "global_flags": flagsFor(global, "")}, nil
	}
	if len(args) > 2 {
		return nil, invalid("expected schema [resource [action]]")
	}
	switch args[0] {
	case "auth":
		if len(args) == 1 {
			return map[string]any{"actions": []string{"status"}}, nil
		}
		if args[1] == "status" {
			return map[string]any{"command": "auth status", "mutating": false}, nil
		}
	case "port-forward":
		if len(args) == 1 {
			return map[string]any{"actions": actions}, nil
		}
		action := args[1]
		var f forwardFlags
		fs, err := f.register(&forwardOp{action: action}, io.Discard)
		if err != nil {
			return nil, usageError{err}
		}
		result := map[string]any{"command": "port-forward " + action, "mutating": mutating(action), "flags": flagsFor(fs, action)}
		switch action {
		case "apply":
			result["constraint"] = "Use --file instead of all rule flags for a batch. Defaults apply only on creation."
		case "delete":
			result["constraint"] = "Requires --yes unless --dry-run."
		case "update":
			result["constraint"] = "Supply at least one rule field. Omitted fields are preserved."
		case "list":
			result["constraint"] = "Only supplied flags filter results."
		}
		return result, nil
	}
	return nil, invalid("unknown schema path")
}
