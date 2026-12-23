# Copyright (c) 2018-2026 Zededa, Inc.
# SPDX-License-Identifier: Apache-2.0

FROM alpine:3.24

# hadolint ignore=DL3018
RUN apk add --no-cache go dnsmasq && \
    mkdir -p /out/usr/sbin && ln -s /usr/sbin/dnsmasq /out/usr/sbin/dnsmasq

ENV GOTOOLCHAIN=local
COPY . /dnstest/
WORKDIR /dnstest
RUN go test -mod=vendor -c -o /out/dnstest

CMD ["/out/dnstest", "-test.v"]
