# unify-cli

A Go CLI for managing UniFi Network through the local controller's HTTP API.
List, inspect, create, edit, enable, disable and delete port forwarding rules.
Uses only the Go standard library. Requires Go 1.22 or newer to build.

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

## Development

```sh
go test '-coverpkg=./...' '-coverprofile=coverage.out' ./...
go tool cover '-func=coverage.out'
go vet ./...
```

The entry point delegates to `internal/cli`. Add a resource command there and
a corresponding service in `internal/unifi` using the shared session client.
Tests run locally without a controller, credentials or GitHub Actions.
