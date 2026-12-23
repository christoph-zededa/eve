FROM alpine:3.24 AS build-base
ENV BUILD_PKGS="abuild bison curl flex tar make linux-headers patch g++ git gcc ncurses-dev autoconf file sudo scdoc texinfo lua5.3-lzlib lua5.3 zlib-dev"
# hadolint ignore=DL3018
RUN apk add --no-cache $BUILD_PKGS

ENV ALPINE_VERSION=3.24.4
ENV APORTS=/home/builder/aports

RUN mkdir -p /tmp/armhf/bin
COPY armv6-alpine-linux-musleabihf-cc /tmp/armhf/bin
RUN chmod a+x /tmp/armhf/bin/armv6-alpine-linux-musleabihf-cc

# setting up building account and output directory
RUN adduser -G abuild -D builder && \
    echo 'builder ALL=(ALL) NOPASSWD:ALL' >> /etc/sudoers && \
    install -d -m 0755 -o builder -g abuild /packages

USER builder

RUN git config --global user.email 'builder@projecteve.dev'
RUN git config --global user.name 'Project EVE'
RUN abuild-keygen -a -n -i
RUN mkdir -p /home/builder/packages "${APORTS}"

ADD --chown=builder:abuild https://github.com/alpinelinux/aports.git#v${ALPINE_VERSION} "${APORTS}"

COPY --chown=builder:abuild patches/aports /home/builder/patches

WORKDIR $APORTS
RUN for patch in /home/builder/patches/*.patch ; do patch -p1 < "$patch" || exit 1 ; done

ADD --chown=builder:abuild https://distfiles.alpinelinux.org/distfiles/v3.24/binutils-2.45.1.tar.xz /var/cache/distfiles/binutils-2.45.1.tar.xz
ADD --chown=builder:abuild https://distfiles.alpinelinux.org/distfiles/v3.24/binutils-with-gold-2.44.tar.xz /var/cache/distfiles/binutils-with-gold-2.44.tar.xz
ADD --chown=builder:abuild https://distfiles.alpinelinux.org/distfiles/v3.24/gcc-15.2.0.tar.xz /var/cache/distfiles/gcc-15.2.0.tar.xz
ADD --chown=builder:abuild https://distfiles.alpinelinux.org/distfiles/v3.24/libucontext-1.5.1.tar.xz /var/cache/distfiles/libucontext-1.5.1.tar.xz
ADD --chown=builder:abuild https://distfiles.alpinelinux.org/distfiles/v3.24/musl-1.2.6.tar.gz /var/cache/distfiles/musl-1.2.6.tar.gz

RUN sudo chmod a+r /var/cache/distfiles/*

# do not unpack files
RUN [ "riscv64" = "$(apk --print-arch)" ] || sh ./scripts/bootstrap.sh "riscv64"
RUN [ "aarch64" = "$(apk --print-arch)" ] || sh -x ./scripts/bootstrap.sh "aarch64"
RUN [ "armhf" = "$(apk --print-arch)" ] || PATH=/tmp/armhf/bin:$PATH sh -x ./scripts/bootstrap.sh "armhf"
RUN [ "x86_64" = "$(apk --print-arch)" ] || sh -x ./scripts/bootstrap.sh "x86_64"

RUN rm -rf /home/builder/packages/main/"$(apk --print-arch)"/gcc-pass2*
RUN cp -r /home/builder/packages/main/"$(apk --print-arch)" /packages/

FROM build-base AS build-amd64
FROM build-base AS build-arm64
FROM build-base AS build-armhf
# we do not support cross-compilers for riscv64 host
# as gcc-gnat is not available on riscv64
# we cannot build cross-compilers without additional patches
FROM alpine:3.24 AS build-riscv64

# hadolint ignore=DL3006
FROM build-${TARGETARCH} AS build
RUN mkdir -p /packages

FROM scratch
COPY --from=build /packages /packages
