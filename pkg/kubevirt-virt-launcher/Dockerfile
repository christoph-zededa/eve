# syntax=docker/dockerfile-upstream:1.5.0-rc2-labs

# Copyright (c) 2026 Zededa, Inc.
# SPDX-License-Identifier: Apache-2.0

# KubeVirt's virt-launcher for eve-k, built from the source of the KubeVirt
# version eve-k runs, on CentOS Stream 10 instead of upstream's CentOS Stream
# 9: eve-k needs libvirt >= 12.1.0 for host USB bus/port matching, and
# upstream's v1.7.3 image ships 10.10.0. The packages are upstream's
# (hack/rpm-deps.sh), pinned to the versions KubeVirt's own CS10 build uses;
# unpinned ones are whatever CS10 has at build time, and
# /virt-launcher.packages lists what a build got. CS10 builds x86_64 for
# x86-64-v3, so amd64 nodes need AVX2.
#
# Nothing runs this image. It carries the launcher as a docker-archive,
# /virt-launcher.tar, for pkg/kube to ship and kube-init to import into
# containerd, and the image reference inside it in /virt-launcher.ref.

ARG CS10_IMAGE=quay.io/centos/centos:stream10@sha256:abf577fce5826c48210096f341287db694188426dcc0f8b68a02d0d96b936d33

ARG KUBEVIRT_VERSION=v1.7.3
ARG KUBEVIRT_COMMIT=9b20f69c621f367c75a0fb5d1844bbfcae8bd571
ARG KUBEVIRT_BUILD_DATE=2026-04-23T16:53:50Z
ARG KUBEVIRT_SHA256=d44ec6ffe8b7a824b6e8810fb9b82e6e5e3bc37b8685bd828bc79809a7b27780
# Upstream's toolchain for v1.7.3 (WORKSPACE go_register_toolchains).
ARG GO_VERSION=1.24.9
ARG GO_SHA256_AMD64=5b7899591c2dd6e9da1809fde4a2fad842c45d3f6b9deb235ba82216e31e34a6
ARG GO_SHA256_ARM64=9aa1243d51d41e2f93e895c89c0a2daf7166768c4a4c3ac79db81029d295a540

ARG LIBVIRT_VERSION=12.5.0-4.el10
ARG QEMU_VERSION=10.1.0-28.el10
ARG SWTPM_VERSION=0.9.0-6.el10
ARG PASST_VERSION=0^20260728.gf8df3f1-1.el10
ARG VIRTIOFSD_VERSION=1.13.3-2.el10
ARG EDK2_VERSION=20260221-6.el10
ARG SEABIOS_VERSION=1.17.0-1.el10

ARG LAUNCHER_PKGS="acl curl vim-minimal coreutils-single glibc-minimal-langpack libcurl-minimal \
    libvirt-client-${LIBVIRT_VERSION} libvirt-daemon-driver-qemu-${LIBVIRT_VERSION} \
    passt-${PASST_VERSION} qemu-kvm-core-${QEMU_VERSION} qemu-kvm-device-usb-host-${QEMU_VERSION} \
    swtpm-tools-${SWTPM_VERSION} virtiofsd-${VIRTIOFSD_VERSION} \
    ethtool findutils nftables nmap-ncat procps-ng selinux-policy selinux-policy-targeted tar xorriso"
ARG LAUNCHER_PKGS_AMD64="edk2-ovmf-${EDK2_VERSION} seabios-${SEABIOS_VERSION} \
    qemu-kvm-device-display-virtio-gpu-${QEMU_VERSION} qemu-kvm-device-display-virtio-vga-${QEMU_VERSION} \
    qemu-kvm-device-display-virtio-gpu-pci-${QEMU_VERSION} qemu-kvm-device-usb-redirect-${QEMU_VERSION}"
ARG LAUNCHER_PKGS_ARM64="edk2-aarch64-${EDK2_VERSION} \
    qemu-kvm-device-display-virtio-gpu-${QEMU_VERSION} \
    qemu-kvm-device-display-virtio-gpu-pci-${QEMU_VERSION} qemu-kvm-device-usb-redirect-${QEMU_VERSION}"

FROM ${CS10_IMAGE} AS build
ARG TARGETARCH
ARG KUBEVIRT_VERSION
ARG KUBEVIRT_COMMIT
ARG KUBEVIRT_BUILD_DATE
ARG KUBEVIRT_SHA256
ARG GO_VERSION
ARG GO_SHA256_AMD64
ARG GO_SHA256_ARM64
ARG LIBVIRT_VERSION
SHELL ["/bin/bash", "-o", "pipefail", "-c"]

# virt-launcher links libvirt, so its headers must match the runtime libvirt;
# the compilers are whatever CS10 has.
# hadolint ignore=DL3041
RUN dnf -y --enablerepo=crb --setopt=install_weak_deps=False install \
        gcc glibc-static pkgconf-pkg-config tar gzip "libvirt-devel-${LIBVIRT_VERSION}" && \
    dnf clean all

ADD https://go.dev/dl/go${GO_VERSION}.linux-${TARGETARCH}.tar.gz /go.tar.gz
ADD https://github.com/kubevirt/kubevirt/archive/refs/tags/${KUBEVIRT_VERSION}.tar.gz /kubevirt.tar.gz
RUN case "${TARGETARCH}" in \
        amd64) go_sha256=${GO_SHA256_AMD64} ;; \
        arm64) go_sha256=${GO_SHA256_ARM64} ;; \
        *) echo "unsupported TARGETARCH ${TARGETARCH}" >&2; exit 1 ;; \
    esac && \
    printf '%s  %s\n' "${go_sha256}" /go.tar.gz "${KUBEVIRT_SHA256}" /kubevirt.tar.gz | sha256sum -c -
RUN tar -C /usr/local -xzf /go.tar.gz
RUN mkdir /src
RUN tar -C /src --strip-components=1 -xzf /kubevirt.tar.gz
RUN rm /go.tar.gz /kubevirt.tar.gz

# Only virt-launcher needs cgo (libvirt); upstream builds everything with the
# selinux tag and stamps the version like hack/version.sh.
WORKDIR /src
ENV PATH=/usr/local/go/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
ENV GOTOOLCHAIN=local GOFLAGS="-mod=vendor -trimpath"
ARG KUBEVIRT_LDFLAGS="-X kubevirt.io/client-go/version.gitVersion=${KUBEVIRT_VERSION} \
    -X kubevirt.io/client-go/version.gitCommit=${KUBEVIRT_COMMIT} \
    -X kubevirt.io/client-go/version.gitTreeState=clean \
    -X kubevirt.io/client-go/version.buildDate=${KUBEVIRT_BUILD_DATE}"
RUN mkdir -p /out/usr/bin
RUN CGO_ENABLED=1 go build -tags selinux -ldflags "${KUBEVIRT_LDFLAGS}" -o /out/usr/bin/ ./cmd/virt-launcher
RUN CGO_ENABLED=0 go build -tags selinux -ldflags "${KUBEVIRT_LDFLAGS}" -o /out/usr/bin/ \
        ./cmd/virt-launcher-monitor ./cmd/virt-freezer ./cmd/virt-probe ./cmd/virt-tail
RUN gcc -O2 -static -o /out/usr/bin/container-disk /src/cmd/container-disk-v2alpha/main.c
RUN install -m 0755 /src/cmd/virt-launcher/node-labeller/node-labeller.sh /out/usr/bin/node-labeller.sh

FROM ${CS10_IMAGE} AS rootfs
ARG TARGETARCH
ARG KUBEVIRT_VERSION
ARG LAUNCHER_PKGS
ARG LAUNCHER_PKGS_AMD64
ARG LAUNCHER_PKGS_ARM64
SHELL ["/bin/bash", "-o", "pipefail", "-c"]

# hadolint ignore=DL3041
RUN dnf -y --setopt=install_weak_deps=False install tar libcap && \
    dnf clean all

# With --installroot, dnf takes the repository variables ($stream) and the
# signing keys from the install root, so seed both from this image.
RUN mkdir -p /rootfs/etc/dnf /rootfs/etc/pki
RUN cp -a /etc/dnf/vars /rootfs/etc/dnf/
RUN cp -a /etc/pki/rpm-gpg /rootfs/etc/pki/

# The versions that matter are pinned in LAUNCHER_PKGS.
# hadolint ignore=DL3041
RUN case "${TARGETARCH}" in \
        amd64) arch_pkgs=${LAUNCHER_PKGS_AMD64} ;; \
        arm64) arch_pkgs=${LAUNCHER_PKGS_ARM64} ;; \
        *) echo "unsupported TARGETARCH ${TARGETARCH}" >&2; exit 1 ;; \
    esac && \
    read -ra pkgs <<<"${LAUNCHER_PKGS} ${arch_pkgs}" && \
    dnf -y --installroot=/rootfs --releasever=10 --setopt=install_weak_deps=False --nodocs \
        install "${pkgs[@]}" && \
    dnf -y --installroot=/rootfs clean all
RUN rm -rf /rootfs/var/cache/dnf /rootfs/var/lib/dnf /rootfs/var/log/dnf* /rootfs/var/log/hawkey.log

# Laid out like upstream's image (cmd/virt-launcher/BUILD.bazel and the
# launcherbase rpmtree in rpm/BUILD.bazel). libvirt-libs ships /etc/libvirt
# 0700; upstream's image opens it to 0755, which the launcher needs because
# eve-k runs it as qemu (107), not root.
COPY --from=build /out/ /rootfs/
COPY --from=build /src/cmd/virt-launcher/qemu.conf /src/cmd/virt-launcher/virtqemud.conf /rootfs/etc/libvirt/
COPY --from=build /src/cmd/virt-launcher/nsswitch.conf /rootfs/etc/nsswitch.conf
COPY --from=build /src/cmd/virt-launcher/qemu /qemu-hook
COPY --chmod=0755 mkarchive.sh /usr/local/bin/mkarchive.sh
RUN chmod 0755 /rootfs/etc/libvirt
RUN chmod 0644 /rootfs/etc/libvirt/qemu.conf /rootfs/etc/libvirt/virtqemud.conf /rootfs/etc/nsswitch.conf
RUN if [ "${TARGETARCH}" = amd64 ]; then install -D -m 0755 /qemu-hook /rootfs/etc/libvirt/hooks/qemu; fi
RUN rm /qemu-hook
RUN printf '%s\n' "${KUBEVIRT_VERSION}" >/rootfs/.version
RUN printf '%s\n' 'qemu:x:107:107::/home/qemu:/bin/bash' 'root:x:0:0:root:/root:/bin/bash' >/rootfs/etc/passwd
RUN printf '%s\n' 'qemu:x:107:' 'root:x:0:' >/rootfs/etc/group
RUN install -d -m 0755 /rootfs/usr/lib64/qemu-kvm
RUN if [ "$(readlink /rootfs/var/run)" != ../run ]; then rm -rf /rootfs/var/run && ln -s ../run /rootfs/var/run; fi

# Upstream's symlinks that CS10's packages do not create, where the target exists.
RUN if [ -e /rootfs/usr/share/crypto-policies/DEFAULT/openssl.txt ] && \
        [ ! -e /rootfs/etc/crypto-policies/back-ends/openssl.config ] && \
        [ ! -L /rootfs/etc/crypto-policies/back-ends/openssl.config ]; then \
        ln -s /usr/share/crypto-policies/DEFAULT/openssl.txt /rootfs/etc/crypto-policies/back-ends/openssl.config; \
    fi
RUN if [ -e /rootfs/usr/share/crypto-policies/DEFAULT/opensslcnf.txt ] && \
        [ ! -e /rootfs/etc/crypto-policies/back-ends/opensslcnf.config ] && \
        [ ! -L /rootfs/etc/crypto-policies/back-ends/opensslcnf.config ]; then \
        ln -s /usr/share/crypto-policies/DEFAULT/opensslcnf.txt /rootfs/etc/crypto-policies/back-ends/opensslcnf.config; \
    fi
RUN if [ -e /rootfs/usr/bin/ncat ] && [ ! -e /rootfs/usr/bin/nc ] && [ ! -L /rootfs/usr/bin/nc ]; then \
        ln -s /usr/bin/ncat /rootfs/usr/bin/nc; \
    fi
RUN for fd in OVMF_CODE.cc.fd OVMF.amdsev.fd OVMF.inteltdx.fd OVMF.inteltdx.secboot.fd; do \
        if [ -e "/rootfs/usr/share/edk2/ovmf/${fd}" ] && [ ! -e "/rootfs/usr/share/OVMF/${fd}" ] && \
            [ ! -L "/rootfs/usr/share/OVMF/${fd}" ]; then \
            ln -s "../edk2/ovmf/${fd}" "/rootfs/usr/share/OVMF/${fd}"; \
        fi; \
    done

RUN setcap cap_net_bind_service=+ep /rootfs/usr/bin/virt-launcher-monitor
RUN setcap cap_net_bind_service=+ep /rootfs/usr/libexec/qemu-kvm

# The checks read the configs as the launcher user, require virt-launcher to
# resolve libvirt inside the rootfs, and look for the capabilities in the
# archived files, which also catches capabilities lost between steps.
# LD_TRACE_LOADED_OBJECTS is set inside the chroot: set on chroot itself, the
# loader would list chroot's libraries and never run virt-launcher.
RUN chroot --userspec=107:107 /rootfs cat /etc/libvirt/qemu.conf /etc/libvirt/virtqemud.conf /etc/libvirt/virtlogd.conf >/dev/null
RUN libs=$(chroot /rootfs /usr/bin/env LD_TRACE_LOADED_OBJECTS=1 /usr/bin/virt-launcher 2>&1 || true) && \
    if grep -q 'not found' <<<"${libs}" || ! grep -q 'libvirt-admin.so.0 => /' <<<"${libs}"; then \
        echo "${libs}" >&2; exit 1; \
    fi
RUN mkarchive.sh /rootfs "${TARGETARCH}" docker.io/lfedge/eve-kubevirt-virt-launcher "${KUBEVIRT_VERSION}" /out
RUN mkdir /capcheck
RUN tar -xOf /out/virt-launcher.tar "$(tar -tf /out/virt-launcher.tar | grep '/layer.tar$')" | \
        tar -x --xattrs --xattrs-include=security.capability -C /capcheck \
            ./usr/bin/virt-launcher-monitor ./usr/libexec/qemu-kvm
RUN test "$(getcap /capcheck/usr/bin/virt-launcher-monitor /capcheck/usr/libexec/qemu-kvm | grep -c cap_net_bind_service)" = 2
RUN rm -rf /capcheck
RUN rpm --root /rootfs -qa | sort >/out/virt-launcher.packages

FROM scratch
COPY --from=rootfs /out/ /
