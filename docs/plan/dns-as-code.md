# Cloudflare DNS: every record declared in a file and applied by `dynip-ng dns`

**Progress and review:** [`tasks/dns-as-code.md`](../../tasks/dns-as-code.md)
**Executor:** Claude (from a checkout on the Mac; builds and test runs go to a subagent)
**Decision:** [0001 — DNS records are managed by a `dynip-ng dns` command from a private zone file](../decisions/0001-dns-as-code.md)
**Goal:** Every record in the zone, except the ones the daemon keeps up to date, is declared in a YAML zone file kept outside this public repository. `dynip-ng dns plan -f <file>` prints a readable diff between the file and the live zone and changes nothing. `dynip-ng dns apply -f <file>` makes the zone match the file and refuses deletions unless `--allow-delete` is given. Records the daemon updates are declared `dynamic: true`: the file says they exist, and their content stays the daemon's. After an apply, `plan` reports no changes. Nobody edits the declared records in the Cloudflare dashboard any more.

## Current state

| Aspect | Today |
|-|-|
| Dynamic A record | `dynip-ng run` on the router updates it on IP change (`pkg/update/cloudflare.go:68-136`). It updates every A record with the configured name, and errors if none exists (`:130`). |
| Other records (AAAA, CNAME, TXT, MX, ...) | Edited by hand in the Cloudflare dashboard. No history, no review. |
| Cloudflare client | `github.com/cloudflare/cloudflare-go v0.119.0` behind the 3-method `CloudflareAPI` interface (`pkg/update/cloudflare.go:20-24`), mocked in `pkg/update/cloudflare_test.go:13-44`. |
| Create/delete | Not used. v0.119.0 has `CreateDNSRecord`, `DeleteDNSRecord` and an auto-paginating `ListDNSRecords`. |
| Config style | yaml.v3, one `validate()` per section (`pkg/cfg/config.go`), plain `testing` table tests. |
| Credentials | One API token in the daemon config on the router (mode 600). It never leaves the router. |

## Target state

- New package `pkg/dns`: zone file parsing and validation, a pure `Diff` function, plan rendering, and Cloudflare fetch/apply/export behind its own small interface.
- New command `dynip-ng dns` with `plan`, `apply` and `export` subcommands (`cmd/dns.go`).
- The real zone file lives outside this repository. The repository holds code, tests and `addon/dns.yml.example`, which uses only example.com, 192.0.2.0/24 and 2001:db8::/32.
- A dedicated token, scoped to Zone → DNS → Edit and Zone → Zone → Read on the managed zone, is stored in the macOS Keychain and handed to the command only through `CLOUDFLARE_API_TOKEN`.
- `dynip-ng run` behaves exactly as before.

## Decisions

- **The tool is a `dynip-ng dns` subcommand.** It reuses the Cloudflare client, mock style and YAML conventions already in the repo, and adds no runtime, state file or second credential format. Five record types and one zone do not justify a general DNS tool.
- **The library stays at cloudflare-go v0.119.0.** It has every call needed. Moving to the newer, generated major versions would also rewrite the daemon's updater, so it is a separate change. The new `dns.API` interface keeps that migration to one adapter.
- **`dns` has its own interface, `dns.API`.** It adds `CreateDNSRecord` and `DeleteDNSRecord` to the three daemon methods. `*cloudflare.API` satisfies both interfaces, and the daemon's interface stays minimal.
- **Records the daemon updates are declared `dynamic: true`.** A dynamic record has no `content`. `apply` never sends content for it. Updates to its `ttl`, `proxied` or `comment` are PATCHes without `content`, which Cloudflare leaves unchanged, and the daemon already keeps TTL and proxied when it writes the IP (`pkg/update/cloudflare.go:108-116`). A dynamic record missing from the live zone is a plan error, because the daemon would fail on it too.
- **Undeclared records are ignored.** A (name, type) pair that the file never mentions is listed under "unmanaged" in the plan and never changed. Deletions only happen inside a declared (name, type) group, for example a third TXT value at a name where the file lists two.
- **Deletions need `--allow-delete`.** Without it, `apply` refuses the whole plan, not just the deletions.
- **`plan` is read-only; `apply` prints the plan, then writes.** There is no interactive prompt. The user's go happens before `apply` is run.
- **The first import is `dns export`.** It writes the live zone in file format. Running `plan` right after must report no changes. This proves the comparison logic against real data before anything is written.
- **Supported types are A, AAAA, CNAME, TXT and MX.** Fields: `content`, `priority` (MX only), `ttl` (1 = automatic, the default), `proxied` (A/AAAA/CNAME only, default false) and `comment`. Live tags are kept unchanged on update. CAA, SRV and other types are added when a real record needs one. Until then they show as unmanaged, and `export` skips them with a warning.
- **Names are relative to the zone.** `@` is the apex, `www` means `www.example.com`, and `*` is a wildcard. A trailing dot is a validation error.
- **The zone file is decoded strictly** (`yaml.Decoder.KnownFields(true)`). A misspelled field must fail, not silently produce a different zone. The daemon config's lenient decode (`pkg/cfg/config.go:275`) stays as it is.
- **The token comes only from `CLOUDFLARE_API_TOKEN`.** There is no flag, because flags show up in `ps` and shell history. The daemon config is not read either: the Mac has no copy of it, and the router's token stays on the router. Key + email auth is not supported. The token value is never logged or printed.
- **It runs from the Mac checkout.** The zone file is edited there, and the token sits in the Keychain there.
  - Running on the router would need the zone file copied over and `CLOUDFLARE_API_TOKEN` provided to the command there, for example from a root-only environment file.
  - Running in GitHub Actions would need a private repository holding the zone file and a workflow (plan on pull request, apply on merge) with the token as an Actions secret. This public repository cannot host it: the file and the plan output in the logs would be public.

## Zone file format

`addon/dns.yml.example`, committed:

```yaml
---
# Desired state of Cloudflare DNS zones, applied with:
#   dynip-ng dns plan  -f dns.yaml
#   dynip-ng dns apply -f dns.yaml [--allow-delete]
# The API token is read from CLOUDFLARE_API_TOKEN. It needs
# Zone > DNS > Edit and Zone > Zone > Read on these zones.
#
# Records not listed here are left alone and shown as "unmanaged".
# Defaults: ttl 1 (automatic), proxied false, no comment.
zones:
    example.com:
        records:
            # kept up to date by `dynip-ng run`: content is never written here
            - name: "@"
              type: A
              dynamic: true
              comment: managed by dynip-ng run

            - name: "@"
              type: AAAA
              content: 2001:db8::10

            - name: www
              type: CNAME
              content: example.com
              proxied: true

            - name: vpn
              type: A
              content: 192.0.2.10
              ttl: 300

            - name: "@"
              type: MX
              priority: 10
              content: mail.example.com

            - name: "@"
              type: TXT
              content: "v=spf1 mx -all"

            - name: _dmarc
              type: TXT
              content: "v=DMARC1; p=reject"
```

Validation rules (`(*Record).validate`, `(*File).validate`):
- `type` is one of A, AAAA, CNAME, TXT, MX.
- `content` is required unless `dynamic: true`. It is forbidden when `dynamic: true`.
- `dynamic` is allowed only on A and AAAA, and a dynamic record is the only record in its (name, type) group.
- A content must be an IPv4 address and AAAA content an IPv6 address (`netip.ParseAddr`).
- `priority` is required for MX and forbidden otherwise.
- `proxied` is allowed only on A, AAAA and CNAME. A proxied record must have `ttl` 1.
- `ttl` is 1 or between 60 and 86400.
- A CNAME is the only record at its name.
- No two records share (name, type, content, priority).
- The file names at least one zone.

Plan output (`dynip-ng dns plan`):

```
example.com
  + AAAA   www      2001:db8::20               ttl=auto
  ~ CNAME  blog     content: old.example.net -> new.example.net
  ~ A      @        proxied: true -> false     (dynamic, content untouched)
  - TXT    @        "google-site-verification=..."   needs --allow-delete
  unmanaged (not touched): SRV _sip._tcp, CAA @
Plan: 1 to create, 2 to update, 1 to delete.
```

## Phase 1: Record file format

Changes:
- New `pkg/dns/file.go`:
  - ``type File struct { Zones map[string]*Zone `yaml:"zones"` }``, ``type Zone struct { Records []Record `yaml:"records"` }``
  - `type Record struct { Name, Type, Content string; Priority *uint16; TTL int; Proxied bool; Comment string; Dynamic bool }` (yaml tags as in the example)
  - `func Parse(r io.Reader) (*File, error)`: strict decode, apply defaults (TTL 0 → 1), upper-case `Type`, then `validate()`
  - `func ParseFile(path string) (*File, error)`
  - `func (r Record) FQDN(zone string) string`: maps `@` to the zone name and appends `.zone` to everything else
- New `pkg/dns/file_test.go`: table tests in the style of `pkg/cfg/config_test.go`, one case per validation rule plus the full example file. Only example.com and documentation prefixes.
- New `addon/dns.yml.example` (above).

Check: the subagent runs `go test -race ./pkg/dns/...` and `go vet ./...`. The example file parses.

Gate: none.

## Phase 2: Diff and plan output

Changes:
- New `pkg/dns/diff.go`. This is a pure function: no I/O, no Cloudflare types.
  - `type LiveRecord struct { Record; ID string; Tags []string }`
  - `type Op int` with `Create`, `Update`, `Delete`
  - `type Change struct { Op Op; Desired *Record; Live *LiveRecord; Fields []FieldChange }`, `type FieldChange struct { Field, From, To string }`
  - `type Plan struct { Zone string; Changes []Change; Unmanaged []LiveRecord }`, with `Empty() bool` and `Deletes() int`
  - `func Diff(zone string, desired []Record, live []LiveRecord) (Plan, error)`:
    1. Normalize both sides. Lower-case names. Run IPs through `netip.Addr.String()`. Lower-case CNAME and MX targets and strip their trailing dots. Leave TXT content as is.
    2. Group by (FQDN, type). Live groups with no desired group become `Unmanaged`.
    3. In each declared group, match records on their value key: content, plus priority for MX.
    4. Matched pairs with a different ttl, proxied or comment become `Update`.
    5. Pair the leftover desired and live records in sorted order as `Update`, so a single CNAME changes in place instead of conflicting. Leftover desired records become `Create`; leftover live ones become `Delete`.
    6. A dynamic group matches any live record of its type. Content is never compared. Extra live records in that group become `Delete`.
    7. Return an error if a dynamic record is missing live, or if a desired CNAME shares its name with a live record that will not be deleted.
    8. Sort changes by (FQDN, type, op) for stable output.
- New `pkg/dns/render.go`: `func (p Plan) Render(w io.Writer)` prints the format shown above. TTL 1 prints as `auto`.
- New `pkg/dns/diff_test.go`: table-driven. Cases:
  - no change
  - create
  - delete
  - content update in a single-value group
  - multi-value TXT add and remove
  - MX priority change
  - ttl, proxied and comment updates
  - IPv6 written in different forms is no change
  - CNAME trailing dot and case are no change
  - dynamic record with a different live IP is no change
  - dynamic record with a proxied change is an update without content
  - dynamic record missing is an error
  - CNAME conflicting with an unmanaged A is an error
  - undeclared records end up in `Unmanaged`
  - output order is deterministic
- Golden-string test for `Render`.

Check: the subagent runs `go test -race ./pkg/dns/...`.

Gate: none.

## Phase 3: Cloudflare reads and writes

Changes:
- New `pkg/dns/cloudflare.go`:
  - `type API interface { ZoneIDByName(string) (string, error); ListDNSRecords(...); CreateDNSRecord(...); UpdateDNSRecord(...); DeleteDNSRecord(ctx context.Context, rc *cloudflare.ResourceContainer, id string) error }`. Signatures are as in cloudflare-go v0.119.0.
  - `func NewAPIFromEnv() (API, error)`: reads `CLOUDFLARE_API_TOKEN` and calls `cloudflare.NewWithAPIToken`. If the variable is empty it fails with "CLOUDFLARE_API_TOKEN is not set". The error never contains the value.
  - `func Fetch(ctx context.Context, api API, zone string) (zoneID string, live []LiveRecord, err error)`: `ListDNSRecords` with an empty `ListDNSRecordsParams` (auto-paginates), converting each `cloudflare.DNSRecord` to a relative-name `LiveRecord`.
  - `func Apply(ctx context.Context, api API, zoneID string, p Plan, allowDelete bool) error`:
    1. Return an error before any write if `p.Deletes() > 0 && !allowDelete`.
    2. Run deletes, then updates, then creates, so a type change at a name frees it first.
    3. Updates send `Comment: &c` and the live `Tags`. For dynamic records they send no `Content`.
    4. Stop at the first error and return how many changes were applied. Rerunning `plan` shows what is left.
- New `pkg/dns/export.go`: `func Export(zone string, live []LiveRecord) (*File, []LiveRecord)`. It returns the file plus the skipped records of unsupported types. Defaults are omitted from the output.
- New `pkg/dns/cloudflare_test.go`: an in-memory `mockAPI` in the style of `pkg/update/cloudflare_test.go:13-44`, extended with create and delete and a call log. Table tests:
  - Apply order is deletes, updates, creates.
  - Deletes without `allowDelete` make no API calls.
  - A dynamic update carries no content.
  - Tags are kept.
  - An error mid-way stops the run.
  - Idempotency: `Diff` → `Apply` on the mock → `Fetch` → `Diff` gives an empty plan.
  - `Export` → `Diff` against the same live records gives an empty plan.

Check: the subagent runs `go test -race ./...`, `go vet ./...` and `GOOS=linux go build ./...`.

Gate: none. Nothing talks to Cloudflare.

## Phase 4: `dns` command and docs

Changes:
- New `cmd/dns.go`: `dnsCmd` ("Manage Cloudflare DNS records from a zone file") with three subcommands.
  - `plan -f <file> [--zone <name>]`: parse, `NewAPIFromEnv`, `Fetch` and `Diff` per zone, `Render` to stdout. Writes nothing.
  - `apply -f <file> [--zone <name>] [--allow-delete]`: same as plan, then `Apply` per zone and a summary line. With no changes it prints "No changes." and makes no write calls.
  - `export --zone <name> [-o <path>]`: `Fetch` and `Export`, then YAML to stdout or to `-o`, created with mode 0644 and refusing to overwrite. Skipped records are listed on stderr.
  - `-f` is a local flag. The root's persistent `-c` (`cmd/root.go:65`) is not used by `dns`.
- `.gitignore`: add `dns.yaml` and `*.dns.yaml` so a real zone file written into the checkout by mistake is not picked up by `git add`.
- `README.md`: new section "How to manage DNS records". It covers:
  - the token scope
  - `CLOUDFLARE_API_TOKEN`
  - plan/apply/export
  - `dynamic: true`
  - that unmanaged records are left alone
  - that real zone files stay out of the repository
- `cmd/root.go` long help: add a "DNS" paragraph next to "Destinations".

Check:
- The subagent runs `go build ./...`, `go vet ./...`, `go test -race ./...` and `GOOS=linux go build ./...`.
- With the variable unset, `dynip-ng dns plan -f addon/dns.yml.example` fails with the "not set" message.
- `dynip-ng dns --help` lists the three subcommands.
- Claude runs `git grep` on the branch for the real zone name and the router's addresses. Both must come back empty.
- Then Claude opens the pull request. The description states what the change makes available.

Gate: none. Merging is the user's call.

## Phase 5: Token and import

User:
1. Create a token in the Cloudflare dashboard named for this use. Permissions: Zone → DNS → Edit and Zone → Zone → Read. Zone resources: only the managed zone.
2. Store it in the Keychain without echoing it: `security add-generic-password -a "$USER" -s dynip-ng-dns -w`. The command prompts for the value.
3. Decide where the zone file lives (see Open questions).

Claude:
1. Read which record the daemon keeps up to date from the `zones` section of the daemon config on the router. Only that section is read; the token line is never printed.
2. Build: `go build -o ./bin/dynip-ng .` (bin/ is not committed).
3. Export: `CLOUDFLARE_API_TOKEN="$(security find-generic-password -s dynip-ng-dns -w)" ./bin/dynip-ng dns export --zone <zone> -o <private path>`. The token is never echoed.
4. Plan against the exported file. It must report no changes. If it does not, fix the normalization in `Diff`, add a test case built with example.com data, and repeat.
5. Mark the daemon's record `dynamic: true` and remove its `content`. Plan again: still no changes.
6. Commit the file in its private location.

Check: `dns plan` prints no changes, and the unmanaged list holds only types the tool does not support yet.

Gate: none. Every call is a read. The token and the location decision come from the user.

## Phase 6: First change through the file

Claude:
1. Make the change the user asks for in the zone file.
2. Run `dns plan` and show the user the plan output.

User: says go, and says whether deletions are part of it.

Claude:
1. Run `dns apply`, adding `--allow-delete` only if the user approved deletions.
2. Run `dns plan` again. It must report no changes.
3. Query the changed names against the zone's Cloudflare name servers (`dig +short <type> <name> @<ns>`).
4. Commit the zone file in its private location.

Check: the second plan is empty and `dig` returns the new values.

Gate: the `apply` step waits for the user's go. Every later apply follows the same plan → go → apply → plan loop.

## Verification

- `go build ./...`, `go vet ./...`, `go test -race ./...` and `GOOS=linux go build ./...` pass (subagent).
- `Diff` and `Apply` have table tests for every rule above, including the idempotency and export-round-trip tests.
- On the live zone, `dns plan` right after `dns export` reports no changes.
- After each apply, `dns plan` reports no changes and `dig` against the zone's name servers shows the declared values.
- The daemon is unaffected. On the router, `journalctl -u dynip.service -n 50` shows no "record ... was not found" errors. After the next IP change, the dynamic record carries the new address while `dns plan` still reports no changes.
- `git grep` for the real zone name and addresses in this repository returns nothing.

## Rollback

- Code: revert the pull request. `dynip-ng run` was not changed, so the daemon needs nothing.
- Zone:
  1. Check out the previous commit of the private zone file.
  2. Run `dns plan` and review the output with the user.
  3. Run `dns apply`, with `--allow-delete` if the plan has deletions.
  The export from Phase 5 is the baseline from before any write.
- Token: delete it in the Cloudflare dashboard and remove the Keychain item (`security delete-generic-password -s dynip-ng-dns`).

## Open questions

- Where does the private zone file live: a private git repository, or a local directory such as `~/.config/dynip-ng/dns.yaml`? A private repository gives history and leaves room for running from CI later.
