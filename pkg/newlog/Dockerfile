# Copyright (c) 2023 Zededa, Inc.
# SPDX-License-Identifier: Apache-2.0

# hadolint ignore=DL3006
FROM alpine:3.24 AS runtime
ENV PKGS coreutils
# hadolint ignore=DL3018
RUN mkdir -p /out/etc/apk /out/proc /out/tmp /out/var/cache/apk /out/var/cache/misc && \
    chmod 0555 /out/proc && chmod 1777 /out/tmp && \
    cp /etc/apk/repositories /out/etc/apk/ && \
    apk add --no-cache --no-logfile --root /out --initdb --keys-dir /etc/apk/keys \
        busybox alpine-release apk-tools $PKGS

# hadolint ignore=DL3029
FROM --platform=$BUILDPLATFORM alpine:3.24 AS build
ARG TARGETARCH

COPY go.mod /newlog/
COPY go.sum /newlog/
COPY cmd /newlog/cmd
COPY vendor /newlog/vendor

WORKDIR /newlog
ARG GOPKGVERSION

RUN apk add go
RUN GO111MODULE=on CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH} go build -ldflags "-s -w -X=main.Version=${GOPKGVERSION}" -mod=vendor -o /out/usr/bin/newlogd ./cmd

# required for pubsub
RUN rm -rf /out/var/run && mkdir -p /out/run /out/var && ln -s /run /out/var

FROM scratch
COPY --from=runtime /out/ /
COPY --from=build /out/ /
COPY newlogd-init.sh /newlogd-init.sh

WORKDIR /newlog
ENTRYPOINT []
CMD ["/newlogd-init.sh"]
