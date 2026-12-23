# Copyright (c) 2023 Zededa, Inc.
# SPDX-License-Identifier: Apache-2.0
FROM alpine:3.24 AS build
ENV BUILD_PKGS gcc go musl-dev linux-headers
# hadolint ignore=DL3018
RUN apk add --no-cache $BUILD_PKGS

ENV GOPATH=/go PATH=$PATH:/go/bin

# see https://github.com/golang/go/issues/23672
ENV CGO_CFLAGS_ALLOW=(-mrdrnd|-mrdseed)
ARG GOPKGVERSION

COPY cmd/rngd/ /go/src/rngd/
RUN GO111MODULE=auto REQUIRE_CGO=1 go vet /go/src/rngd
RUN GO111MODULE=auto REQUIRE_CGO=1 go test /go/src/rngd
RUN GO111MODULE=auto REQUIRE_CGO=1 go install -buildmode pie -ldflags "-s -w -X main.Version=${GOPKGVERSION} -extldflags \"-fno-PIC -static\"" /go/src/rngd

FROM scratch
ENTRYPOINT []
WORKDIR /
COPY --from=build /go/bin/rngd /sbin/rngd
CMD ["/sbin/rngd"]
