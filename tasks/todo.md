# Hardening plan (keeps purpose: Cloudflare DNS + arbitrary file updates)

## What dynip-ng must be able to do
- Read: config (holds the Cloudflare token), the template file (any path), the state file
- Write: the state file and the output file (any path, e.g. /etc/caddy/..., which can belong to another user)
- Network: netlink (interface addresses), UDP/TCP DNS (OpenDNS), HTTPS to the Cloudflare API
- Never: start other programs, load kernel modules, touch devices, create namespaces

## Changes
1. External IP trust (pkg/listener/listener.go)
   - [x] Checked type assertion on the DNS answer (today a CNAME or other non-A answer panics and kills the daemon)
   - [x] Reject an externally resolved IP that is not a public IPv4 unicast address (private, loopback, link-local, CGNAT, multicast, unspecified), so a spoofed or bogus reply never reaches Cloudflare or the files. The interface IP (isLan=false) is not filtered.
   - [x] Unit tests for both
2. Atomic file output (pkg/update/file.go)
   - [x] Render into a temp file in the same directory, fsync, rename over the output. A failed render no longer leaves a truncated/empty Caddy config.
   - [x] Keep an existing output's mode and owner/group; new files are created 0644
   - [x] Unit test: a failing template leaves the old output intact
3. Token exposure (pkg/cfg)
   - [x] Log a warning (not an error) when the config file is group- or world-readable
4. systemd unit (addon/dynip.service): stays root, no filesystem restrictions
   - [x] NoNewPrivileges, CapabilityBoundingSet=CAP_DAC_OVERRIDE CAP_CHOWN CAP_FOWNER
   - [x] PrivateDevices, ProtectKernelTunables/Modules/Logs, ProtectControlGroups, ProtectClock, ProtectHostname
   - [x] RestrictNamespaces, RestrictRealtime, RestrictSUIDSGID, LockPersonality, MemoryDenyWriteExecute, SystemCallArchitectures=native
   - [x] RestrictAddressFamilies=AF_INET AF_INET6 AF_NETLINK AF_UNIX
   - [x] Wait for network-online.target; fix the `dnyip.service` alias typo
5. Verify: go build, vet, test -race

## Out of scope
- html/template -> text/template (changes rendering behavior)
- DNS-over-HTTPS / multi-resolver lookup for the external IP (bigger behavior change; can follow later)

## Review
- Done: all items above. `go build`, `go vet` (darwin + linux) and `go test -race ./...` pass.
- Changed from the plan:
  - Symlinks at the output path are **followed**: the file they point to is replaced and the link stays. Replacing the link itself would have changed behavior for users who symlink their output. So this gives no protection against a planted symlink; that only matters if untrusted users can write to the output directory.
  - When atomic replacement isn't permitted (no write access to the directory, or not allowed to keep the file's owner, e.g. running unprivileged against a group-writable file), it falls back to rewriting the file in place, after the template has already rendered successfully.
  - The `dnyip.service` alias was dropped instead of renamed: the unit is already called dynip.service.
- Not verified: the systemd unit (no systemd on the dev machine). Run `systemd-analyze verify` and `systemd-analyze security dynip.service` on the target host.
- Pre-existing, untouched: a non-Unix build fails in github.com/els0r/log (it uses log/syslog).
