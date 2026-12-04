FROM golang:1.26.10-alpine@sha256:87c65a688975c0b1d4585d204874c45ca78354670e3a5f11368c5a492303d696 AS builder
WORKDIR /src
RUN apk add --no-cache git ca-certificates
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# The compiler cache stays outside the layers: otherwise each build keeps a new 424 MB copy.
RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/gateway ./cmd/gateway
RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/fixsimulator ./cmd/fixsimulator
RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/devcerts ./cmd/devcerts
RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/admin-password ./cmd/admin-password
RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/siteapi ./cmd/siteapi

FROM alpine:3.24.2@sha256:294b683cb724975bec92580e1e685676bd4b50bda910ddb8c51d4cabeaec77e6 AS gateway
RUN apk add --no-cache ca-certificates tzdata wget
RUN addgroup -g 10001 gateway && adduser -D -H -u 10001 -G gateway gateway && mkdir -p /app/fix-sessions && chown -R gateway:gateway /app
WORKDIR /app
COPY --from=builder /out/gateway /app/gateway
COPY --from=builder /out/admin-password /app/admin-password
COPY migrations /app/migrations
COPY docs /app/docs
ENV MIGRATIONS_PATH=/app/migrations
EXPOSE 8080
EXPOSE 8443
EXPOSE 9080
USER 10001:10001
HEALTHCHECK --interval=10s --timeout=5s --retries=5 --start-period=15s \
  CMD wget -qO- http://127.0.0.1:9080/health || exit 1
ENTRYPOINT ["/app/gateway"]

# REST API of the exchange website: QUIK data, read-only, apart from the gateway.
FROM alpine:3.24.2@sha256:294b683cb724975bec92580e1e685676bd4b50bda910ddb8c51d4cabeaec77e6 AS siteapi
RUN apk add --no-cache ca-certificates tzdata wget
WORKDIR /app
COPY --from=builder /out/siteapi /app/siteapi
EXPOSE 8090
USER 10001:10001
HEALTHCHECK --interval=10s --timeout=5s --retries=5 --start-period=10s \
  CMD wget -qO- http://127.0.0.1:8090/health || exit 1
ENTRYPOINT ["/app/siteapi"]

FROM alpine:3.24.2@sha256:294b683cb724975bec92580e1e685676bd4b50bda910ddb8c51d4cabeaec77e6 AS devcerts
RUN mkdir /certs && chown 10001:10001 /certs
COPY --from=builder /out/devcerts /app/devcerts
USER 10001:10001
ENTRYPOINT ["/app/devcerts"]

FROM alpine:3.24.2@sha256:294b683cb724975bec92580e1e685676bd4b50bda910ddb8c51d4cabeaec77e6 AS fixsimulator
WORKDIR /app
COPY --from=builder /out/fixsimulator /app/fixsimulator
EXPOSE 5001 5002
USER 10001:10001
ENTRYPOINT ["/app/fixsimulator"]
