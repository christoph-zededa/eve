FROM alpine:3.24

ENV BUILD_PKGS="jq pciutils usbutils lsblk"

# hadolint ignore=DL3018
RUN apk add --no-cache $BUILD_PKGS

WORKDIR /usr/bin
COPY spec.sh .

SHELL ["/bin/ash", "-eo", "pipefail", "-c"]

RUN echo "Testing spec.sh -v..." && \
    ./spec.sh -v | tee /dev/stderr | jq . > /dev/null

RUN echo "Testing spec.sh..." && \
    ./spec.sh | tee /dev/stderr | jq . > /dev/null

CMD ["./spec.sh", "-v"]