# syntax=docker/dockerfile-upstream:1.5.0-rc2-labs
# Copyright (c) 2026 Zededa, Inc.
# SPDX-License-Identifier: Apache-2.0
#
# runc for the rootfs, built from source the way linuxkit's pkg/runc builds
# it (static, seccomp enabled) but on eve-alpine, and linked without the
# symbol table and DWARF sections: with them runc is 17 MB that cost 7 MB
# in the compressed rootfs.

ARG LFEDGE_EVE_SBOM_TOOLS_AUTO_TAG
FROM lfedge/eve-sbom-tools:${LFEDGE_EVE_SBOM_TOOLS_AUTO_TAG} AS sbom-tools

FROM alpine:3.24 AS build
ENV BUILD_PKGS="bash gcc git go libc-dev libseccomp-dev libseccomp-static linux-headers make"
# hadolint ignore=DL3018
RUN apk add --no-cache $BUILD_PKGS

ENV RUNC_VERSION=v1.3.3
ADD https://github.com/opencontainers/runc.git#${RUNC_VERSION} /runc
WORKDIR /runc
# The build linuxkit/runc uses, plus -s -w.
RUN make static BUILDTAGS="seccomp" EXTRA_FLAGS="-buildmode pie" EXTRA_LDFLAGS="-s -w -extldflags \\\"-fno-PIC -static\\\""

# the package is only the binary, the hooks linuxkit's init runs around the
# onboot and shutdown containers, and the SBOM record.
RUN mkdir -p /out/usr/bin /out/etc/init.d /out/etc/shutdown.d
RUN cp runc /out/usr/bin/runc
RUN ln -s /usr/bin/service /out/etc/init.d/010-onboot
RUN ln -s /usr/bin/service /out/etc/shutdown.d/010-onshutdown
COPY --from=sbom-tools /bin/register-sbom-pkg.sh /bin/
RUN register-sbom-pkg.sh -n runc -v "${RUNC_VERSION#v}" -l Apache-2.0 -u https://github.com/opencontainers/runc

FROM scratch
WORKDIR /
ENTRYPOINT []
COPY --from=build /out/ /
