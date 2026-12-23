FROM alpine:3.24 AS build

ENV PKGS="dosfstools libarchive-tools binutils mtools xorriso mkinitfs squashfs-tools"
# hadolint ignore=DL3018
RUN mkdir -p /out/etc/apk /out/proc /out/tmp /out/var/cache/apk /out/var/cache/misc && \
    chmod 0555 /out/proc && chmod 1777 /out/tmp && \
    cp /etc/apk/repositories /out/etc/apk/ && \
    apk add --no-cache --no-logfile --root /out --initdb --keys-dir /etc/apk/keys \
        busybox alpine-release apk-tools $PKGS

RUN echo "mtools_skip_check=1" >> /out/etc/mtools.conf

# from https://git.alpinelinux.org/aports/tree/main/mkinitfs/mkinitfs.post-install?id=7b64ec6e904040bd75ea21529b4fce61c908a553
# we need to simulate mkinitfs.post-install from the original APK file
# --- Quote ---
# safety. if nlplug-findfs is missing in the initramfs image we may end up
# with an unbootable system.
RUN if ! grep -q -w /sbin/nlplug-findfs  /out/etc/mkinitfs/features.d/base.files; then \
        echo "/sbin/nlplug-findfs" >> /out/etc/mkinitfs/features.d/base.files; \
    fi
RUN echo /bin/grep >> /out/etc/mkinitfs/features.d/base.files

FROM scratch
COPY --from=build /out /
COPY . /
WORKDIR /
ENTRYPOINT [ "/make-efi" ]
