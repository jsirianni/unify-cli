package cli

import (
	"io"
	"strings"
	"testing"
)

func TestInvalidCommands(t *testing.T) {
	for _, args := range []string{"bad", "list extra", "get", "delete --id 1", "update --id 1", "create", "update --id 1 --port 0", "update --id 1 --to-port 65536", "update --id 1 --to ::1", "update --id 1 --source 10.0.0.1/24", "update --id 1 --interface wifi", "update --id 1 --protocol icmp", "enable --id 1 --enabled=false", "update --id 1 --name="} {
		if _, err := parseForward(strings.Fields(args), io.Discard); err == nil {
			t.Errorf("accepted %s", args)
		}
	}
}

func TestCreateDefaults(t *testing.T) {
	op, err := parseForward(strings.Fields("create --name web --port 65535 --to 192.168.1.2 --to-port 1"), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{"proto": `"tcp"`, "enabled": "false", "log": "false", "src": `"any"`, "pfwd_interface": `"wan"`, "dst_port": `"65535"`, "fwd_port": `"1"`} {
		if string(op.changes[k]) != v {
			t.Errorf("%s: got %s want %s", k, op.changes[k], v)
		}
	}
}

func TestExplicitFlagsOnly(t *testing.T) {
	op, err := parseForward(strings.Fields("update --id abc --log=false --enabled=false --source 10.0.0.0/8"), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if len(op.changes) != 3 || string(op.changes["enabled"]) != "false" || string(op.changes["log"]) != "false" || string(op.changes["src"]) != `"10.0.0.0/8"` {
		t.Fatal(op)
	}
}
