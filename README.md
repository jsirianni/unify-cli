# unify-cli

A Go CLI for managing UniFi Network through the local controller's HTTP API.
List, inspect, create, edit, enable, disable and delete port forwarding rules.
Uses only the Go standard library. Requires Go 1.22 or newer to build.

[Binary releases](https://github.com/jsirianni/unify-cli/releases) · [Automation guide](doc/automation.md) · [Codex skill](skills/unify-cli/SKILL.md)

## Quick start

From the repository root in PowerShell, use a local controller account.

```powershell
go build .
$env:UNIFI_URL = 'https://gateway.example.com'
$env:UNIFI_USERNAME = 'network-operator'
$env:UNIFI_PASSWORD = Read-Host 'Controller password' -AsSecureString | ForEach-Object { [System.Net.NetworkCredential]::new('', $_).Password }
.\unify-cli.exe port-forward list
Remove-Item Env:UNIFI_PASSWORD
```

See the [usage guide](doc/usage.md) for controller modes, TLS, examples and JSON output.
New rules start disabled. The CLI targets the local Network UI's legacy REST API.
Compatibility can vary by firmware. Tests use mock controllers.

## Automation

```sh
unify-cli schema port-forward apply
unify-cli port-forward list --enabled --fields _id,name,dst_port
unify-cli port-forward apply --name demo --port 8443 --to 192.168.1.20 --to-port 443 --dry-run
```

Apply by exact name or use `--file rules.json` for a batch. Preview any
mutation with `--dry-run`. See the [automation guide](doc/automation.md)
for profile selection, JSON results, error codes and Codex setup.

## Development

```sh
go test '-coverpkg=./...' '-coverprofile=coverage.out' ./...
go tool cover '-func=coverage.out'
go vet ./...
```

The entry point delegates to `internal/cli`. Add a resource command there and
a corresponding service in `internal/unifi` using the shared session client.
Tests run locally without a controller, credentials or GitHub Actions.

## Releases

Push a version tag such as `v1.2.3` to run the release workflow. Branch pushes
and pull requests do not run Actions. GoReleaser produces the following raw
executables and a SHA-256 manifest named `checksums.txt`.

| Platform | Asset |
| --- | --- |
| macOS Apple Silicon | `unify-cli_darwin_arm64` |
| Linux x86-64 | `unify-cli_linux_amd64` |
| Linux ARM64 | `unify-cli_linux_arm64` |
| Windows x86-64 | `unify-cli_windows_amd64.exe` |
| Windows ARM64 | `unify-cli_windows_arm64.exe` |

Verify the download against the manifest, rename it to `unify-cli` or
`unify-cli.exe` and place it on PATH. Run `chmod +x unify-cli` on macOS or Linux.
To test packaging locally use `goreleaser check` and
`goreleaser release --snapshot --clean` (replaces the generated dist directory).
