FROM alpine:3.24 AS memory-monitor-build

ENV BUILD_PKGS gcc musl-dev make linux-headers cmake build-base
ENV PKGS alpine-baselayout curl strace procps
# hadolint ignore=DL3018
RUN apk add --no-cache $BUILD_PKGS
# hadolint ignore=DL3018
RUN mkdir -p /out/etc/apk /out/proc /out/tmp /out/var/cache/apk /out/var/cache/misc && \
    chmod 0555 /out/proc && chmod 1777 /out/tmp && \
    cp /etc/apk/repositories /out/etc/apk/ && \
    apk add --no-cache --no-logfile --root /out --initdb --keys-dir /etc/apk/keys \
        busybox alpine-release apk-tools $PKGS

COPY . /root/memory-monitor

WORKDIR /root/memory-monitor

RUN make dist
RUN chmod +x /root/memory-monitor/dist/memory-monitor-handler.sh

FROM scratch
WORKDIR /
# Create base Linux layout, copying from /out (installed by the apk add above)
COPY --from=memory-monitor-build /out/ /
# Copy all the memory-monitor artifacts
COPY --from=memory-monitor-build /root/memory-monitor/dist/memory-monitor /sbin/
COPY --from=memory-monitor-build /root/memory-monitor/dist/memory-monitor-handler.sh /sbin/
COPY --from=memory-monitor-build /root/memory-monitor/dist/memory-monitor.conf /etc/

ENTRYPOINT []
# Run the memory-monitor with the -f flag to run in foreground, so that the container does not exit
# immediately after starting, as LinuxKit does not support running daemon processes.
CMD ["/sbin/memory-monitor", "-f"]



