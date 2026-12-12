# syntax=docker/dockerfile:1
# Go compiles on the builder's platform and cross-compiles the executable for
# the target (linux/arm64 for small servers): no emulation is needed to build. The
# runtime image holds only the static executable.
FROM --platform=$BUILDPLATFORM golang:1.26-bookworm@sha256:d9c68c2c51161e12fd77e4c6320687c9cd86e1af1e3ad6e6cd63ff970641453c AS build
WORKDIR /source
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
COPY extensions ./extensions
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
ARG COMMIT=
ARG BUILT=
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
      -ldflags="-s -w -X mosaune/internal/core.version=${VERSION} -X mosaune/internal/core.commit=${COMMIT} -X mosaune/internal/core.built=${BUILT}" \
      -o /out/mosaune ./cmd/mosaune \
 && mkdir -p /empty-data && chmod 700 /empty-data

FROM scratch
ARG VERSION=dev
ARG COMMIT=
LABEL org.opencontainers.image.title="Mosaune" \
      org.opencontainers.image.source="https://github.com/car-lito/mosaune-next" \
      org.opencontainers.image.description="Noyau Mosaune et extensions approuvées" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${COMMIT}"
COPY --from=build /out/mosaune /mosaune
# Root certificates of the pinned builder image, for HTTPS calls (TMDB).
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build --chown=65532:65532 /empty-data /data
USER 65532:65532
ENV MOSAUNE_ADDR=0.0.0.0:47841 MOSAUNE_DATA_DIR=/data MOSAUNE_MEDIA_DIR=/media
WORKDIR /data
EXPOSE 47841
STOPSIGNAL SIGTERM
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD ["/mosaune", "-healthcheck"]
ENTRYPOINT ["/mosaune"]
