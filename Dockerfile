# The builder runs on the native platform and cross-compiles, so arm64 needs no emulation.
FROM --platform=$BUILDPLATFORM golang:1.27 AS builder

WORKDIR /go/src/app
COPY . .

# Release builds pass the git tag (vX.Y.Z); it becomes the MCP server version.
ARG VERSION=dev
ARG TARGETOS TARGETARCH
# Static binary without symbols, debug info, build ID or local paths.
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w -buildid= -X main.version=${VERSION}" -o /app .

# scratch has no tzdata/netbase/passwd/etc, which distroless bundles but this
# app never uses (no time zone handling, single static binary, no users/groups).
# The golang image already has the CA bundle for the HTTPS call to the NYT API.
FROM scratch

COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /app /app
ENTRYPOINT ["/app"]
