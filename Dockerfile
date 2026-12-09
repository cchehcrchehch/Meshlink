# syntax=docker/dockerfile:1

FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
COPY mobile ./mobile
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/meshlink ./cmd/meshlink

FROM alpine:3.20
RUN apk add --no-cache iproute2 ca-certificates
COPY --from=build /out/meshlink /usr/local/bin/meshlink
COPY docker/entrypoint.sh /usr/local/bin/entrypoint.sh
RUN chmod +x /usr/local/bin/entrypoint.sh
ENV MODE=server NAME=relay LISTEN=:7800
EXPOSE 7800/tcp
EXPOSE 7800/udp
ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]
