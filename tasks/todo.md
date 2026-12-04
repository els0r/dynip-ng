# Switch logging from els0r/log to els0r/telemetry

## Scope decision
- Adopt **`github.com/els0r/telemetry/logging`** only (slog-based).
- **Not** `tracing` / `metrics`: dynip-ng is a single-host daemon with no collector and no HTTP server; `metrics` is Gin middleware. Adding OTel would be dependencies without a consumer. Can follow later if needed.
- `telemetry/logging` has **no tagged release** — the Go proxy resolves `@latest` to pseudo-version `v0.0.0-20260623103818-71399df24310` (the root `v1.3.0` tag contains no module). Pin that pseudo-version (or tag `logging/v1.x.y` upstream first — preferable, since we own the repo).

## API mapping (els0r/log → telemetry/logging)
| Old | New |
|-|-|
| `log.Logger` (interface) | `*logging.L` |
| `log.NewFromString(dest, log.WithLevel(log.GetLevel(lvl)))` | `logging.Init(logging.LevelFromString(lvl), encoding, opts...)` → returns `ShutdownFunc` |
| `log.NewDevNullLogger()` (package default) | slog default until `Init`; tests can `Init(..., WithOutput(io.Discard))` |
| `Debugf/Infof/Warnf/Errorf` | same names exist; convert to structured `Info(msg, "key", val)` |
| `Warn(err)` (non-string arg) | `Warn("msg", "error", err)` — signature is now `(msg string, args ...any)` |

## Config change (breaking)
Old `logging.destination` mixed sink and format: `console | json | syslog | devnull`. New lib separates them.

New `LoggingConfig`:
```yaml
logging:
  level: info          # debug|info|warn|error
  encoding: logfmt     # logfmt|json|plain
  output: stdout       # stdout|stderr|devnull|<file path>
```
**Decision: clean break.** `destination` is simply gone; no detection, no migration help. An old key is ignored by the YAML decoder and the defaults apply.
- Unknown level/encoding → validation error at config parse time (`LevelFromString` returns `LevelUnknown`, `New` rejects it).

## Steps
1. **Dependency**
   - [x] `go get github.com/els0r/telemetry/logging@<version>`; drop `github.com/els0r/log` and its indirects (logrus, fatih/color, goccy/go-json, ...) via `go mod tidy`.
2. **Config** (`pkg/cfg/config.go`, `config_test.go`)
   - [x] Replace `Destination` with `Encoding`, `Output` in `LoggingConfig`.
   - [x] Defaults: `level: info, encoding: logfmt, output: stdout`.
   - [x] Table tests: invalid level, invalid encoding, empty output, defaults applied.
3. **Bootstrap** (`pkg/logging` → delete; `cmd/run.go`)
   - [x] Delete `pkg/logging` (the wrapper becomes redundant: the library owns the global logger).
   - [x] In `run`: `shutdown, err := logging.Init(level, encoding, logging.WithFileOutput(output), logging.WithName("dynip-ng"), logging.WithVersion(version.Version))`; `defer shutdown()`.
   - [x] Replace `sigExitChan` with `signal.NotifyContext(cmd.Context(), SIGTERM, SIGINT)` so a root ctx exists to pass down.
   - [x] Permission warning: `logger.Warn("config file is group/world readable", "path", cfgPath, "error", err)`.
4. **Listener** (`pkg/listener/listener.go`)
   - [x] Remove the `log` field; get logger via `logging.FromContext(ctx)`.
   - [x] `Run(ctx)` instead of returning a stop channel; loop exits on `ctx.Done()`. Derive the per-check timeout ctx from it (today it's `context.Background()`, so SIGTERM can't cancel an in-flight Cloudflare call).
   - [x] Enrich ctx once: `logging.WithFields(ctx, slog.String("iface", cfg.Iface))`.
   - [x] Structured messages, e.g. `Info("ip changed", "ipv4", ips.IPv4)`, `Error("destination update failed", "destination", u.Name(), "error", err)`, `Info("destinations updated", "duration_ms", ...)`.
   - [x] Update `listener_test.go` for the `Run(ctx)` signature.
5. **Updaters** (`pkg/update/cloudflare.go`, `file.go`)
   - [x] Drop `log` struct fields and `logging.Get()`; use `logging.FromContext(ctx)` inside `Update` (ctx is already passed). Rename `_ context.Context` in `FileUpdate.Update`.
   - [x] Structured keys: `zone`, `record`, `ip`, `records_updated`, `path`.
   - [x] Log-or-return: drop any log line that duplicates an error that is also returned.
   - [x] Never log the Cloudflare token (audit `Debugf("running with config: %s", l.cfg)` — `ListenConfig.String()` only prints interval/iface, OK).
6. **Docs / packaging**
   - [x] `addon/dynip-ng.yml.example`: new `logging` block, link to telemetry/logging.
   - [x] `addon/dynip.service`: `StandardOutput=syslog` is deprecated in systemd → `StandardOutput=journal`; drop `syslog.target` from `After=`.
7. **Verify**
   - [x] `go build ./...`, `go vet ./...` (darwin + `GOOS=linux`), `go test -race ./...`.
   - [x] `GOOS=windows go build ./...` — should now pass (old lib's `log/syslog` blocked it; see previous review).
   - [x] Run once locally with JSON and logfmt configs; eyeball output and SIGTERM shutdown.
   - [x] `grep -r els0r/log` returns nothing.

## Open questions
- ~~Tag `logging/v1.0.0` upstream or pin the pseudo-version?~~ → pinned latest pseudo-version `v0.0.0-20260623103818-71399df24310`.
- ~~Keep the legacy `destination` mapping, or make a clean break?~~ → clean break.

## Review
- Done: all steps above. `els0r/log` and its indirect deps (logrus, fatih/color, goccy/go-json, ...) are gone.
- Changed from the plan:
  - (revised after review) No legacy-`destination` detection or README migration note: clean break means just removing it.
  - `listener.New` has no ctx, so its one debug line uses `logging.Logger()`.
  - `Listener.Run(ctx)` now blocks until ctx is done (was: returns a stop channel). The listener test now also asserts that Run returns after cancel.
- Verified: build (darwin/linux/windows), vet (darwin/linux), `go test -race ./...`; manual runs with JSON and logfmt configs, and clean exit on SIGTERM.
- Pre-existing bugs seen here were fixed in a follow-up (see below).

# Pre-existing issues fixed
- [x] `getLocalAddress` picks the interface's first IPv4 address (via `firstIPv4`) and errors if there is none. Before, macOS `en0` returned its IPv6 link-local address and the file destination was written empty. Verified: en0 now resolves to its IPv4.
- [x] `update()` reset-on-failure defer now reads `err` at return (closure, not a parameter). `err` is set when the IP lookup fails, any destination update fails, or the state write fails. A failed state *read* no longer counts. Tests: `TestUpdateStateHandling`.
- [x] Root `PersistentPreRun` sets `SilenceUsage`: config/runtime errors print only `Error: ...`, invalid flags still print usage.
- Verified: `go build`, `go vet` (darwin + linux), `go test -race ./...` pass.
