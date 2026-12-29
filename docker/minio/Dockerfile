FROM alpine:3.22 AS download
ARG RELEASE=RELEASE.2025-09-07T16-13-09Z
# Classic Docker does not supply TARGETARCH. Read the target image's architecture.
RUN apk add --no-cache curl && \
    platform="$(apk --print-arch)" && \
    case "$platform" in \
        x86_64) arch=amd64 ;; \
        aarch64) arch=arm64 ;; \
        *) echo "Unsupported MinIO architecture: $platform" >&2; exit 1 ;; \
    esac && \
    file="minio.linux-${arch}.${RELEASE}" && \
    url="https://github.com/minio/minio/releases/download/${RELEASE}/${file}" && \
    curl -fsSL --retry 3 "$url" -o minio && \
    curl -fsSL --retry 3 "$url.sha256sum" -o checksum && \
    echo "$(awk 'NR==1 {print $1}' checksum)  minio" | sha256sum -c - && \
    chmod 755 minio

FROM alpine:3.22
COPY --from=download /minio /usr/local/bin/minio
ENTRYPOINT ["minio"]
