# Lessons

## Harden around the tool's purpose, not against it

dynip-ng exists to (a) update Cloudflare DNS records and (b) rewrite arbitrary user-chosen files (e.g. Caddy config) whenever the IP changes. A first attempt sandboxed the systemd unit with `ProtectSystem=strict` and `DynamicUser`, which broke (b). Simply reverting it was also wrong: it threw away the restrictions that had nothing to do with file writes.

**Rule:** Before hardening, list what the program must read, write, execute and call over the network, and keep all of it working. Restrict only what's unrelated to that (kernel tunables, devices, namespaces, unused capabilities, unused socket families, privilege escalation). Look for risks in the data flow too (untrusted inputs, non-atomic writes), not just in the deployment unit.

## "Clean break" means delete, not guard

When the user chose a clean break for a removed config key, I still kept the field around to detect it and reject old configs with a migration message, plus a README migration section. That is the compatibility dance they had just declined. This is a small personal project, not a widely used library.

**Rule:** When the user opts out of backward compatibility, remove the old thing outright. No detection shims, no deprecation errors, no migration docs unless asked. Size the ceremony to the project.

## Describe the outcome, not the path, and keep other repos out

A PR description and commit message named the private repo the workflow came from and explained what was changed from it ("instead of container images"). That leaked a private repo name into a public one and made reviewers read about a process they don't need.

**Rule:** PR descriptions, commit messages and docs say what the change makes available. Don't mention sources, alternatives that were dropped, or how the work was done. Never name another repo unless the user asks.
