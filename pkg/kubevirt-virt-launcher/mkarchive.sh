#!/bin/bash
# Copyright (c) 2026 Zededa, Inc.
# SPDX-License-Identifier: Apache-2.0
#
# mkarchive.sh ROOTFS ARCH REPO VERSION OUTDIR
#
# Packs ROOTFS into a single-layer docker-archive, OUTDIR/virt-launcher.tar,
# for containerd to import, and writes the image reference the archive
# carries to OUTDIR/virt-launcher.ref. The tag is VERSION plus the first 12
# hex digits of the image config digest, so it changes whenever the content
# does: devices skip importing a reference they already have.
set -euo pipefail

if [ $# -ne 5 ]; then
    echo "usage: $0 ROOTFS ARCH REPO VERSION OUTDIR" >&2
    exit 2
fi
rootfs=$1
arch=$2
repo=$3
version=$4
outdir=$5

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# Fixed PAX header names and no atime/ctime keep the layer reproducible;
# security.capability carries the file capabilities set on the rootfs.
tar --create --file="$work/layer.tar" --directory="$rootfs" \
    --format=posix --pax-option='exthdr.name=%d/PaxHeaders/%f,delete=atime,delete=ctime' \
    --sort=name --numeric-owner --xattrs --xattrs-include=security.capability .
diffhex=$(sha256sum "$work/layer.tar" | cut -c1-64)

printf '{"architecture":"%s","os":"linux","config":{"User":"0","WorkingDir":"/","Env":["PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"],"Entrypoint":["/usr/bin/virt-launcher"]},"rootfs":{"type":"layers","diff_ids":["sha256:%s"]}}' \
    "$arch" "$diffhex" >"$work/config.json"
cfghex=$(sha256sum "$work/config.json" | cut -c1-64)
ref="$repo:$version-${cfghex:0:12}"

mkdir -p "$work/archive/$diffhex"
mv "$work/layer.tar" "$work/archive/$diffhex/layer.tar"
mv "$work/config.json" "$work/archive/$cfghex.json"
printf '[{"Config":"%s.json","RepoTags":["%s"],"Layers":["%s/layer.tar"]}]' \
    "$cfghex" "$ref" "$diffhex" >"$work/archive/manifest.json"

mkdir -p "$outdir"
tar --create --file="$outdir/virt-launcher.tar" --directory="$work/archive" \
    --sort=name --owner=0 --group=0 --numeric-owner --mtime=@0 \
    manifest.json "$cfghex.json" "$diffhex/layer.tar"
printf '%s\n' "$ref" >"$outdir/virt-launcher.ref"
