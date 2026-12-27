# The claims service: one static binary, run as api, ingest or decide.
# CMD picks the command to build: claims (the default), fakegateway,
# policyadmin or wikifeed.
FROM golang:1.25 AS build
ARG CMD=claims
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /app ./cmd/${CMD}

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /app /app
# The brokers' policies, which policyadmin serves (its -data default).
COPY testdata/policies.jsonl.gz /data/policies.jsonl.gz
USER nonroot
ENTRYPOINT ["/app"]
