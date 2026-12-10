# 0001 — DNS records are managed by a `dynip-ng dns` command from a private zone file

**Date:** 2026-12-10 · **Status:** accepted

## Decision

Cloudflare DNS records are declared in a YAML zone file and applied with `dynip-ng dns plan|apply`, built into this repository with cloudflare-go v0.119.0. The zone file lives outside this public repository. Records the daemon updates are declared `dynamic: true`: the file says they exist, and their content belongs to `dynip-ng run`. Records the file does not declare are left alone. The command runs from the Mac checkout with a dedicated, zone-scoped token passed through `CLOUDFLARE_API_TOKEN`.

## Why

- The repository already has the Cloudflare client, a mockable interface and a YAML config style. A diff and three API calls are a small addition. A second tool brings its own runtime, config language and credential handling for one zone.
- The daemon and the zone file have to share the zone without overwriting each other. A per-record `dynamic` flag that the apply path respects is easy to express here and hard to express in a general tool.
- A pure `Diff` function is easy to unit-test against example data. The plan output is what the user approves before any write.
- The repository is public. Real names and addresses must stay out of code, tests, docs, history and CI logs.

## Rejected

- **Terraform/OpenTofu with the Cloudflare provider:** needs a state file and somewhere to store it, an import step for each record, and `ignore_changes` rules to stay out of the daemon's way. Too heavy for one zone.
- **DNSControl:** a JavaScript DSL, a separate binary and its own credentials file. The daemon's records would need ignore rules kept in step by hand.
- **OctoDNS:** a Python environment and a provider plugin, for the same result.
- **Deleting undeclared records on apply:** one missing line could remove a working record. Unmanaged records are listed in the plan instead.
- **Running from GitHub Actions in this repository:** the zone file and the plan output in the logs would be public.
- **Letting the daemon read the zone file:** it couples a long-running root process to a file it does not need.
- **Moving to cloudflare-go v4+ now:** v0.119.0 has every call needed. A migration would also touch the daemon's updater.
- **Key + email auth and reading the token from the daemon config:** the global key is too broad, and the router's token stays on the router.

## Rules

- No real zone data in this repository: no names, addresses, exports or plan output in code, tests, docs, commits or pull requests. Examples use example.com, 192.0.2.0/24 and 2001:db8::/32.
- The zone file is the source of truth for every record it declares. Those records are not edited in the dashboard.
- Records the daemon updates are declared `dynamic: true`. `dns apply` never writes their content, and the daemon writes nothing else.
- `dns plan` never writes. `dns apply` runs only after the user's go. Deletions need `--allow-delete`.
- Undeclared records are never touched. To manage one, add it to the file.
- The token comes only from `CLOUDFLARE_API_TOKEN`. Its scope is Zone → DNS → Edit and Zone → Zone → Read on the managed zones. It is never printed, logged or passed as a flag.
- A new record type is added only when a real record needs it, together with its `Diff` test cases.
