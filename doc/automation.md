# Automation

Install a [release binary](https://github.com/jsirianni/unify-cli/releases) as
`unify-cli` (`unify-cli.exe` on Windows) on PATH, or run `go install .`.
Copy [skills/unify-cli](../skills/unify-cli) to `~/.agents/skills/unify-cli`
for user-wide Codex discovery. Start a new session and ask Codex to preview
a change with `$unify-cli`. Configure [credentials](usage.md#connect) in the
calling environment. Keep secrets out of prompts and rule files.

## Discover and query

```sh
unify-cli schema
unify-cli schema port-forward
unify-cli schema port-forward apply
unify-cli auth status
unify-cli port-forward list --port 443 --enabled --fields _id,name,fwd,fwd_port
unify-cli --output table port-forward list --name demo --fields name,enabled
```

Schema is offline and always JSON. Auth status logs in and reports the selected
site and controller. Site access is checked when you query a resource.
Use `--profile lab` to select `UNIFI_LAB_URL`, `UNIFI_LAB_USERNAME` and
`UNIFI_LAB_PASSWORD` together. Profiles accept letters, digits and underscores,
are uppercased and never fall back to unprefixed credentials.
Repeat global flags before the resource for every invocation.

List filters use the same names and types as create flags. Supplied filters
must all match exactly, including case. Use `--enabled=false` for disabled rules.
Filtering and projection happen locally after fetching the site's rules.
Use controller keys for `--fields`. Missing fields return null.

## Preview and apply

```sh
unify-cli port-forward apply --name demo --port 8443 --to 192.168.1.20 --to-port 443 --source 203.0.113.8 --dry-run
```

All mutations accept `--dry-run`. Login still occurs, but no rule writes occur.
Delete previews omit `--yes`. A preview describes the intended change and cannot
guarantee controller acceptance. Remove `--dry-run` to execute with fresh state.

Apply identifies a rule by exact name. Zero matches creates with the
[create defaults](usage.md#create-and-update-flags). One match updates only
supplied fields. Multiple matches fail before writing. Use update by ID to
rename. Apply skips identical writes. Plans report `action` (created, updated,
deleted or unchanged), `dry_run`, `changed`, `changes` keyed by controller field
with before/after values, and an ID when available. In previews, changed means
a change would occur. Verify by listing the exact name after applying.

For multiple rules, save a UTF-8 JSON array as `rules.json`. Use strings
including for ports, and JSON booleans for enabled and log.

```json
[
  {"name":"demo","port":"8443","to":"192.168.1.20","to-port":"443","source":"203.0.113.8"},
  {"name":"game","port":"2302","to":"192.168.1.21","to-port":"2302","protocol":"udp","enabled":false}
]
```

```sh
unify-cli port-forward apply --file rules.json --dry-run
unify-cli port-forward apply --file rules.json
```

Batch apply validates all entries and checks names against one snapshot
before writes. Results are an array in input order. Unlisted rules remain
untouched. Writes run sequentially and stop on failure. Earlier writes persist.
Avoid concurrent edits and read back state before retrying.

## Process contract

By default stdout contains one JSON result. `--output table` is for display.
Errors produce one JSON object on stderr with `error.code`, `error.message`
and `error.retryable`. Automatic retries are disabled because a failed request
may have reached the controller. Help prints usage on stderr and exits zero.

| Exit | Meaning |
| --- | --- |
| 0 | Success |
| 1 | unexpected |
| 2 | invalid_arguments |
| 3 | authentication |
| 4 | not_found |
| 5 | conflict |
| 6 | connection |
| 7 | permission_denied |
| 8 | api_error |
