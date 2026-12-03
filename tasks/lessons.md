# Lessons

## Harden around the tool's purpose, not against it

dynip-ng exists to (a) update Cloudflare DNS records and (b) rewrite arbitrary user-chosen files (e.g. Caddy config) whenever the IP changes. A first attempt sandboxed the systemd unit with `ProtectSystem=strict` and `DynamicUser`, which broke (b). Simply reverting it was also wrong: it threw away the restrictions that had nothing to do with file writes.

**Rule:** Before hardening, list what the program must read, write, execute and call over the network, and keep all of it working. Restrict only what's unrelated to that (kernel tunables, devices, namespaces, unused capabilities, unused socket families, privilege escalation). Look for risks in the data flow too (untrusted inputs, non-atomic writes), not just in the deployment unit.
