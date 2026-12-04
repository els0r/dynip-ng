# Dynamic IP Updater

> Listens on your external interface and updates your files and Cloudflare DNS records

[![GoDoc](https://godoc.org/github.com/els0r/dynip-ng?status.svg)](https://godoc.org/github.com/els0r/dynip-ng/)
[![Go Report Card](https://goreportcard.com/badge/github.com/els0r/dynip-ng)](https://goreportcard.com/report/github.com/els0r/dynip-ng)

## Overview

This tool was born out of a simple problem: not having access to a static IP address. Since configuration for some programs relies on the IP being explicitly specified, it's annoying to adapt configuration whenever the external IP changes.

The same goes for DNS records that are hosted on Cloudflare. If the external IP is listed in one of your zone's records, why log in every time and change it manually?

Cloudflare has an API and `go` provides a templating language. This small tool leverages the two.

## How to install

Pre-built archives for `linux/amd64`, `linux/arm64` and `linux/armv7` are attached to every [GitHub release](https://github.com/els0r/dynip-ng/releases). See [How to deploy](#how-to-deploy) for unpacking them.

To build from source, run

```bash
go get github.com/els0r/dynip-ng
cd $GOPATH/src/github.com/els0r/dynip-ng
go generate
```

This will fetch the source code, compile it (with the version baked into the binary) and provide a deployable archive with `systemd` files and an example configuration.

## How to configure

Check [the example configuration](./addon/dynip-ng.yml.example) for how to configure the tool.

The configuration can be verified with

```bash
dynip-ng config -c /path/to/config/file
```

## How to run

To start the listener from the command line, run

```bash
dynip-ng run -c /path/to/config/file
```

If you are debian-based and want to run it as a daemon (recommended), copy the `dynip.service` file to your `systemd` files and run

```bash
systemctl enable dynip.service
systemctl start dynip.service
```

## How to deploy

If you want to deploy the TAR archive with the pre-defined directory structure (see [install.sh](./install.sh)), run

```bash
tar xf dynip.tar.bz2 -C / --strip-components=2
```

## How to release

Releases are cut from `master` with [git-cliff](https://git-cliff.org), which derives the next version and the changelog from [Conventional Commits](https://www.conventionalcommits.org) (PR titles are checked in CI):

```bash
./scripts/release.sh
git push --follow-tags
```

Pushing the tag triggers the [release workflow](./.github/workflows/release.yml), which creates the GitHub release and attaches the archives.

## Bug Reports

Please use the [issue tracker](https://github.com/els0r/dynip-ng/issues) for bugs and feature requests.

## License

See the [LICENSE](./LICENSE) file for usage conditions.
