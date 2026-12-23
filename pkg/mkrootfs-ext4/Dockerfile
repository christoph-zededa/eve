FROM alpine:3.24 AS build

ENV PKGS dosfstools libarchive-tools binutils mtools sfdisk sgdisk xfsprogs \
         e2fsprogs util-linux coreutils multipath-tools squashfs-tools
# hadolint ignore=DL3018
RUN mkdir -p /out/etc/apk /out/proc /out/tmp /out/var/cache/apk /out/var/cache/misc && \
    chmod 0555 /out/proc && chmod 1777 /out/tmp && \
    cp /etc/apk/repositories /out/etc/apk/ && \
    apk add --no-cache --no-logfile --root /out --initdb --keys-dir /etc/apk/keys \
        busybox alpine-release apk-tools $PKGS

COPY . /out/

FROM scratch
COPY --from=build /out/ /
ENTRYPOINT [ "/make-rootfs" ]
