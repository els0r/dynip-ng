#!/bin/bash

set -eufo pipefail

BASE=./absolute
ARCHIVE=${ARCHIVE:-dynip.tar.bz2}

rm -rf ${BASE}

mkdir -p ${BASE}/opt/dynip/bin \
		 ${BASE}/opt/dynip/etc \
	     ${BASE}/opt/dynip/var \
	     ${BASE}/etc/systemd/system

echo "*** installing binary ***"
cd pkg/version
export COMMIT_SHA=$( git rev-parse HEAD )
export VERSION=${VERSION:-$( git describe --tags --always --dirty )}
# make_version.go runs on the host, not the release target
GOOS= GOARCH= GOARM= go generate
cd ../../

go build -o ${BASE}/opt/dynip/bin

echo "*** writing system files ***"
cp addon/dynip.service ${BASE}/etc/systemd/system/dynip.service
cp addon/dynip-ng.yml.example ${BASE}/opt/dynip/etc/dynip-ng.yml.example

echo "*** creating deployable archive ***"
# create an archive
tar cjf ${ARCHIVE} ${BASE} 2>&1 > /dev/null
