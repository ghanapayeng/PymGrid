FROM alpine:3.22 AS download
ARG TARGETARCH
ARG RELEASE=RELEASE.2025-09-07T16-13-09Z
RUN apk add --no-cache curl && \
    file="minio.linux-${TARGETARCH}.${RELEASE}" && \
    url="https://github.com/minio/minio/releases/download/${RELEASE}/${file}" && \
    curl -fsSL --retry 3 "$url" -o minio && \
    curl -fsSL --retry 3 "$url.sha256sum" -o checksum && \
    echo "$(awk 'NR==1 {print $1}' checksum)  minio" | sha256sum -c - && \
    chmod 755 minio

FROM alpine:3.22
COPY --from=download /minio /usr/local/bin/minio
ENTRYPOINT ["minio"]
