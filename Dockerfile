# BuildKit selects the matching, already-built static binary. Alpine supplies CA roots.
FROM alpine:3.23
ARG TARGETARCH
COPY --chmod=0555 dist/autoanime-linux-${TARGETARCH} /usr/local/bin/autoanime
ENV HOME=/data
USER 10001:10001
EXPOSE 7890/tcp
ENTRYPOINT ["/usr/local/bin/autoanime", "serve"]
CMD ["--bind", "0.0.0.0:7890", "--data", "/data", "--downloads", "/downloads", "--interval", "15m", "--max-active", "3"]
