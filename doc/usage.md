# Using unify-cli

Build with `go build .` from the repository root. Examples use PowerShell.
On macOS or Linux, run `./unify-cli` and set the same environment variables
with `export`.

## Connect

Set `UNIFI_URL` to the HTTPS origin of your console, including a nonstandard
port if needed. Omit the UI path. Set `UNIFI_USERNAME` and `UNIFI_PASSWORD`
to credentials for a local account with the necessary Network permissions.
See the [PowerShell setup](../README.md#quick-start). The password is plain
text in the process environment. Clear it when finished. Cloud login and
interactive MFA are unsupported.

See the [automation guide](automation.md) for apply, bulk JSON input, dry runs,
filters, schema, authentication checks and the Codex skill.

Global options go **before** the resource name.

```powershell
.\unify-cli.exe --help
.\unify-cli.exe --site default port-forward list
.\unify-cli.exe --standalone --site office port-forward list
.\unify-cli.exe port-forward create --help
```

| Option | Behavior |
| --- | --- |
| `--output FORMAT` | JSON by default. Use table for human-readable output. |
| `--profile NAME` | Select a named set of environment variables. |
| `--site NAME` | Site short name from the controller URL, default `default`. Use letters, digits, underscores or hyphens. |
| `--standalone` | Use a standalone Network application, often on port 8443. The default is UniFi OS. |
| `--insecure` | Disable server certificate verification for this invocation. This exposes credentials to interception. Prefer a trusted certificate and matching hostname. |

Each invocation logs in once and keeps cookies in memory. UniFi OS uses
`/api/auth/login` and the `/proxy/network` prefix. Standalone uses
`/api/login` and no prefix. Rules live at `/api/s/{site}/rest/portforward`
under that prefix. Requests time out after 15 seconds each.

## Manage a rule

Replace the example LAN address and documentation-only source IP with your
own values. Verify the destination, source restriction and WAN before enabling.
Enabling a rule may expose a service to incoming internet traffic.

```powershell
.\unify-cli.exe port-forward create --name demo --port 8443 --to 192.168.1.20 --to-port 443 --source 203.0.113.8
.\unify-cli.exe port-forward list
$id = Read-Host 'Paste the rule _id from the list'
.\unify-cli.exe port-forward get --id $id
.\unify-cli.exe port-forward update --id $id --port 9443 --log
.\unify-cli.exe port-forward enable --id $id
.\unify-cli.exe port-forward disable --id $id
.\unify-cli.exe port-forward delete --id $id --yes
```

Deletion is permanent and requires `--yes`. Use the rule's `_id`, not its name.
For a non-default site, repeat `--site NAME` on every invocation.

### Create and update flags

| Flag | Accepted value | Create default |
| --- | --- | --- |
| `--name` | Nonblank rule name | Required |
| `--port` | Single WAN port, 1–65535 | Required |
| `--to` | Destination IPv4 address | Required |
| `--to-port` | Single internal port, 1–65535 | Required |
| `--protocol` | `tcp`, `udp`, `tcp_udp` | `tcp` |
| `--source` | `any`, IPv4 address or network such as `203.0.113.0/24` | `any` |
| `--interface` | `wan`, `wan2`, `both` | `wan` |
| `--log` | `--log` or `--log=false` | false |
| `--enabled` | `--enabled` or `--enabled=false` | false |

Updates require at least one change. Update, enable and disable read the
current rule, merge only the requested changes and PUT the full rule back.
Avoid simultaneous edits to the same rule because a concurrent change can be lost.

## Output and troubleshooting

Successful commands print JSON to stdout. List returns an array, get returns
one object, and ordinary CRUD writes return the controller's data or `[]` for an empty response.
For example, to view enabled rules in PowerShell:

```powershell
$rules = .\unify-cli.exe port-forward list | ConvertFrom-Json
$rules | Where-Object enabled | Select-Object _id, name, dst_port, fwd, fwd_port
```

Failures write JSON to stderr with a [nonzero exit code](automation.md#process-contract). Check local credentials for
401, permissions for 403, and the site and controller mode for 404.
After a timeout, list rules before retrying a write to avoid duplicates.
