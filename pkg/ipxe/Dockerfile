ARG LFEDGE_EVE_SBOM_TOOLS_AUTO_TAG
FROM lfedge/eve-sbom-tools:${LFEDGE_EVE_SBOM_TOOLS_AUTO_TAG} AS sbom-tools

FROM alpine:3.24 AS build

ENV BUILD_PKGS="patch make gcc perl util-linux-dev git mtools linux-headers musl-dev xz-dev"
# hadolint ignore=DL3018
RUN apk add --no-cache $BUILD_PKGS
# hadolint ignore=DL3018
RUN mkdir -p /out/etc/apk /out/proc /out/tmp /out/var/cache/apk /out/var/cache/misc && \
    chmod 0555 /out/proc && chmod 1777 /out/tmp && \
    cp /etc/apk/repositories /out/etc/apk/ && \
    apk add --no-cache --no-logfile --root /out --initdb --keys-dir /etc/apk/keys \
        busybox alpine-release apk-tools

ENV IPXE_VERSION="5b3ebf8b24ae40a6f9f9f78491702d508f843e56"

ADD https://github.com/ipxe/ipxe.git#${IPXE_VERSION} /ws
WORKDIR /ws

COPY embedded.cfg src/embedded.cfg
COPY *patch /tmp/

# hadolint ignore=DL4006
RUN cat /tmp/*patch | patch -p1

# bin/ipxe.iso
ENV TARGET_x86_64="bin-x86_64-efi/ipxe.efi bin/ipxe.dsk bin/ipxe.lkrn bin/undionly.kpxe"
ENV TARGET_aarch64="bin-arm64-efi/ipxe.efi"
ENV TARGET_riscv64="clean"

RUN eval make -j "$(getconf _NPROCESSORS_ONLN)" -C src DOWNLOAD_PROTO_HTTPS=1 NO_ERROR=1 EMBED=embedded.cfg \$TARGET_`uname -m`
RUN mkdir -p /ws/src/bin-riscv64 && touch /ws/src/bin-riscv64/ipxe.riscv64 && touch /ws/src/bin-riscv64/ipxe.riscv64.debug
RUN mv /ws/src/bin/undionly.kpxe /ws/src/bin/ipxe.undionly 2>/dev/null || :
RUN rm /ws/src/bin*/*.*.*

COPY --from=sbom-tools /bin/register-sbom-pkg.sh /bin/
# Register ipxe in the APK DB, mandatory for it to be included in the SBOM.
RUN register-sbom-pkg.sh -n ipxe -v "${IPXE_VERSION:0:8}" -l GPL-2.0-only -u https://ipxe.org

FROM scratch
COPY --from=build /out/lib/apk/db/installed /lib/apk/db/installed
COPY --from=build /ws/src/bin*/ipxe.* /
