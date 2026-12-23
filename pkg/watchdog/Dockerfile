# Copyright (c) 2023 Zededa, Inc.
# SPDX-License-Identifier: Apache-2.0

ARG LFEDGE_EVE_SBOM_TOOLS_AUTO_TAG
FROM lfedge/eve-sbom-tools:${LFEDGE_EVE_SBOM_TOOLS_AUTO_TAG} AS sbom-tools

FROM alpine:3.24 AS watchdog-build
ENV BUILD_PKGS build-base file libtirpc-dev linux-headers tar util-linux
ENV PKGS alpine-baselayout musl-utils libsmartcols
# hadolint ignore=DL3018
RUN apk add --no-cache $BUILD_PKGS
# hadolint ignore=DL3018
RUN mkdir -p /out/etc/apk /out/proc /out/tmp /out/var/cache/apk /out/var/cache/misc && \
    chmod 0555 /out/proc && chmod 1777 /out/tmp && \
    cp /etc/apk/repositories /out/etc/apk/ && \
    apk add --no-cache --no-logfile --root /out --initdb --keys-dir /etc/apk/keys \
        busybox alpine-release apk-tools $PKGS

# Version 5.16
ENV WATCHDOGD_VERSION 5.16
ENV WATCHDOGD_SRC_DIR watchdog-${WATCHDOGD_VERSION}
ENV WATCHDOGD_SRC_TAR ${WATCHDOGD_SRC_DIR}.tar
ENV WATCHDOGD_SRC_TGZ ${WATCHDOGD_SRC_TAR}.gz
ENV WATCHDOGD_MIRROR_URL https://jaist.dl.sourceforge.net/project/watchdog/watchdog/
ENV WATCHDOGD_SRC_URL ${WATCHDOGD_MIRROR_URL}/${WATCHDOGD_VERSION}/${WATCHDOGD_SRC_TGZ}

WORKDIR /
COPY ${WATCHDOGD_SRC_TGZ} /
RUN tar --absolute-names -zxf /${WATCHDOGD_SRC_TGZ}

# Apply local patches
COPY patches-${WATCHDOGD_SRC_DIR} /patches

WORKDIR /${WATCHDOGD_SRC_DIR}

RUN \
    echo "Applying local patches." ; \
    set -e && for patch in /patches/*.diff; do \
        echo "Applying patch from file $patch"; \
        patch -p1 < "$patch"; \
    done

# XXX: NFS 'support' is a right pain on alpine, and of unclear benefit.
ENV CONFIGURE_OPTS "--disable-nfs"

RUN \
    CPPFLAGS=-I/usr/include/tirpc ./configure ${CONFIGURE_OPTS} && make -j "$(getconf _NPROCESSORS_ONLN)" && make install DESTDIR=/out

COPY --from=sbom-tools /bin/register-sbom-pkg.sh /bin/
# Register watchdog in the APK DB, mandatory for it to be included in the SBOM.
RUN register-sbom-pkg.sh -n watchdog -v "${WATCHDOGD_VERSION}" -l GPL-2.0-only -u https://sourceforge.net/projects/watchdog

FROM scratch
WORKDIR /
COPY --from=watchdog-build /out/ /
COPY --from=watchdog-build /bin/wdctl /bin/wdctl
COPY init.sh /
COPY watchdog.conf.seed /etc/
COPY watchdog-report.sh /sbin/

ENTRYPOINT []
CMD ["/init.sh"]
