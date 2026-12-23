# syntax=docker/dockerfile-upstream:1.5.0-rc2-labs

# Copyright (c) 2023-2025 Zededa, Inc.
# SPDX-License-Identifier: Apache-2.0

ARG LFEDGE_EVE_SBOM_TOOLS_AUTO_TAG
FROM lfedge/eve-sbom-tools:${LFEDGE_EVE_SBOM_TOOLS_AUTO_TAG} AS sbom-tools

FROM alpine:3.24 AS build
ENV BUILD_PKGS meson ninja git go libc-dev glib-dev make gcc udev dbus-dev libgudev-dev
ENV PKGS alpine-baselayout dbus glib kmod kmod-dev libgudev
# hadolint ignore=DL3018
RUN apk add --no-cache $BUILD_PKGS
# hadolint ignore=DL3018
RUN mkdir -p /out/etc/apk /out/proc /out/tmp /out/var/cache/apk /out/var/cache/misc && \
    chmod 0555 /out/proc && chmod 1777 /out/tmp && \
    cp /etc/apk/repositories /out/etc/apk/ && \
    apk add --no-cache --no-logfile --root /out --initdb --keys-dir /etc/apk/keys \
        busybox alpine-release apk-tools $PKGS

ENV MM_VERSION=1.22.0
ENV LIBMBIM_VERSION=1.30.0
ENV LIBQMI_VERSION=1.34.0
ENV LIBQRTR_VERSION=1.2.2
ENV PICOCOM_COMMIT=1acf1ddabaf3576b4023c4f6f09c5a3e4b086fb8
ENV LENOVO_WWAN_UNLOCK_COMMIT=1c0753d709f0efa57575c5a7491bc5456417b073

ADD https://github.com/linux-mobile-broadband/libqrtr-glib.git#${LIBQRTR_VERSION} /libqrtr
WORKDIR /libqrtr
RUN meson build --buildtype=release --prefix=/usr --sysconfdir=/etc --libdir=/usr/lib \
          -Dgtk_doc=false -Dintrospection=false && \
    ninja -C build && \
    ninja -C build install

COPY --from=sbom-tools /bin/register-sbom-pkg.sh /bin/
# Register libqrtr-glib in the APK DB, mandatory for it to be included in the SBOM.
RUN register-sbom-pkg.sh -n libqrtr-glib -v "${LIBQRTR_VERSION}" -l LGPL-2.1-only -u https://github.com/linux-mobile-broadband/libqrtr-glib

ADD https://github.com/linux-mobile-broadband/libmbim.git#${LIBMBIM_VERSION} /libmbim
WORKDIR /libmbim
RUN meson build --buildtype=release --prefix=/usr --sysconfdir=/etc --libdir=/usr/lib \
          -Dbash_completion=false -Dintrospection=false -Dman=false && \
    ninja -C build && \
    ninja -C build install

# Register libmbim in the APK DB, mandatory for it to be included in the SBOM.
RUN register-sbom-pkg.sh -n libmbim -v "${LIBMBIM_VERSION}" -l LGPL-2.1-only -u https://github.com/linux-mobile-broadband/libmbim

ADD https://github.com/linux-mobile-broadband/libqmi.git#${LIBQMI_VERSION} /libqmi
WORKDIR /libqmi
RUN meson build --buildtype=release --prefix=/usr --sysconfdir=/etc --libdir=/usr/lib \
          -Dbash_completion=false -Dintrospection=false -Dman=false && \
    ninja -C build && \
    ninja -C build install

# Register libqmi in the APK DB, mandatory for it to be included in the SBOM.
RUN register-sbom-pkg.sh -n libqmi -v "${LIBQMI_VERSION}" -l LGPL-2.1-only -u https://github.com/linux-mobile-broadband/libqmi

ADD https://github.com/linux-mobile-broadband/ModemManager.git#${MM_VERSION} /mm
WORKDIR /mm
RUN meson build --buildtype=release --prefix=/usr --sysconfdir=/etc --libdir=/usr/lib \
          -Dmbim=true -Dqmi=true -Dbash_completion=false -Dintrospection=false -Dpolkit=no \
          -Dsystemd_suspend_resume=false -Dsystemdsystemunitdir=no -Dsystemd_journal=false && \
    ninja -C build && \
    ninja -C build install

# Register ModemManager in the APK DB, mandatory for it to be included in the SBOM.
RUN register-sbom-pkg.sh -n ModemManager -v "${MM_VERSION}" -l GPL-2.0-only -u https://gitlab.freedesktop.org/mobile-broadband/ModemManager

ADD https://github.com/npat-efault/picocom.git#${PICOCOM_COMMIT} /picocom
WORKDIR /picocom
# Need this patch to build with musl: https://github.com/npat-efault/picocom/commit/1acf1ddabaf3576b4023c4f6f09c5a3e4b086fb8
RUN make -j "$(getconf _NPROCESSORS_ONLN)" && strip picocom && cp picocom /usr/bin/

# Register picocom in the APK DB, mandatory for it to be included in the SBOM.
RUN register-sbom-pkg.sh -n picocom -v "${PICOCOM_COMMIT:0:8}" -l GPL-2.0-only -u https://github.com/npat-efault/picocom

# Install FCC-unlock scripts/tools provided by device vendors
ADD https://github.com/lenovo/lenovo-wwan-unlock.git#${LENOVO_WWAN_UNLOCK_COMMIT} /lenovo-wwan-unlock
WORKDIR /lenovo-wwan-unlock
RUN cp libmbimtools.so /out/usr/lib/ && chmod 444 /out/usr/lib/libmbimtools.so
RUN cp libdpr.so.2.0.1 /out/usr/lib/ && chmod 444 /out/usr/lib/libdpr.so.2.0.1
RUN mkdir -p /out/opt/lenovo/ && \
    cp DPR_Fcc_unlock_service /out/opt/lenovo/ && chmod 544 /out/opt/lenovo/DPR_Fcc_unlock_service
COPY --chown=root:root --chmod=500 fcc-unlock /out/usr/lib/ModemManager/fcc-unlock.d

# Register lenovo-wwan-unlock in the APK DB, mandatory for it to be included in the SBOM.
RUN register-sbom-pkg.sh -n lenovo-wwan-unlock -v "${LENOVO_WWAN_UNLOCK_COMMIT:0:8}" -l proprietary -u https://github.com/lenovo/lenovo-wwan-unlock

RUN strip /usr/bin/*cli /usr/libexec/*proxy

RUN mkdir -p /var/run/dbus/

COPY mmagent /mmagent
WORKDIR /mmagent
RUN CGO_ENABLED=0 go build -v -ldflags "-s -w"

FROM scratch

ENTRYPOINT []
WORKDIR /
COPY --from=build /out/ /

# Only for troubleshooting purposes.
COPY --from=build /usr/bin/mmcli /usr/bin/qmicli /usr/bin/mbimcli /usr/bin/picocom /usr/bin/

# To enable modem firmware upgrades directly from EVE
COPY --from=build /usr/bin/qmi-firmware-update /usr/bin/

COPY --from=build /usr/libexec/*proxy /usr/libexec/
COPY --from=build /usr/sbin/ModemManager /usr/bin/
COPY --from=build /mmagent/mmagent /usr/bin/

COPY --from=build /usr/lib/libqrtr*.so.[0-9] /usr/lib/
COPY --from=build /usr/lib/libmbim*.so.[0-9] /usr/lib/libqmi*.so.[0-9] /usr/lib/
COPY --from=build /usr/lib/libmm*.so.[0-9] /usr/lib/

COPY --from=build /etc/ModemManager /etc/ModemManager
COPY --from=build /usr/lib/ModemManager /usr/lib/ModemManager
COPY --from=build /usr/share/ModemManager /usr/share/ModemManager

COPY --from=build /etc/dbus-1 /etc/dbus-1
COPY --from=build /usr/share/dbus-1 /usr/share/dbus-1
COPY --from=build /bin/udevadm /bin/udevadm
COPY --from=build /usr/lib/udev/rules.d /lib/udev/rules.d

COPY mm-init.sh /usr/bin/mm-init.sh
CMD ["/usr/bin/mm-init.sh"]
