# The tickets service: a static binary on a distroless, non-root base.
FROM golang:1.25.4 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /tickets ./cmd/tickets

FROM gcr.io/distroless/static-debian12:nonroot
# The language rankeddebugging's leaderboard shows beside your solution.
# Rewrite the service in another language? Change it here.
LABEL dev.rankeddebugging.language="go"
COPY --from=build /tickets /tickets
ENTRYPOINT ["/tickets"]
