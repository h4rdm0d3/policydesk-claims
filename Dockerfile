# The claims service: one static binary, run as api, ingest or decide.
# CMD picks the command to build: claims (the default) or fakegateway.
FROM golang:1.25 AS build
ARG CMD=claims
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /app ./cmd/${CMD}

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /app /app
USER nonroot
ENTRYPOINT ["/app"]
