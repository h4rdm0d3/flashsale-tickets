# syntax=docker/dockerfile:1
# The tickets service: a static binary on a distroless, non-root base.
FROM golang:1.25.4 AS build
WORKDIR /src
COPY go.mod go.sum ./
# Go's module and build caches are kept between builds (cache mounts): in a
# lab, deploy --from rebuilds a small change in seconds instead of
# compiling everything again. They aren't part of the image.
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /tickets ./cmd/tickets

FROM gcr.io/distroless/static-debian12:nonroot
# The language rankeddebugging's leaderboard shows beside your solution.
# Rewrite the service in another language? Change it here.
LABEL dev.rankeddebugging.language="go"
COPY --from=build /tickets /tickets
ENTRYPOINT ["/tickets"]
