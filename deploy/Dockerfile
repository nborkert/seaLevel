# syntax=docker/dockerfile:1
# Multi-stage build: compile a static Go binary, ship it on distroless
# (no shell, no package manager, runs as non-root). Build from the repo root:
#   docker build -f deploy/Dockerfile -t first-paycheck .

# Base images are pinned by digest (looked up 2026-12-20 from the registry
# HTTP API; multi-arch index digests). To update: see deploy/README.md,
# "Updating pinned images".
FROM golang:1.27.5-bookworm@sha256:d545147393d9f53226bb60624f0f53a6173493c9d3eb456ec800e15b9152036e AS build
WORKDIR /src
ARG CMD=server
# Standard library only: go.mod has no requirements, so there is nothing to download.
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
ENV CGO_ENABLED=0 GOOS=linux GOFLAGS=-mod=readonly
RUN go vet ./... && go test ./... && \
    go build -trimpath -ldflags "-s -w" -o /out/server "./cmd/${CMD}"

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
COPY --from=build /out/server /server
USER nonroot:nonroot
ENV PORT=8080
EXPOSE 8080
ENTRYPOINT ["/server"]
