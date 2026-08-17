FROM golang:1.20-alpine AS build
WORKDIR /src
COPY . .
RUN apk add --no-cache git
RUN go build -o /usr/local/bin/vpnserver ./cmd/vpnserver

FROM alpine:3.18
RUN apk add --no-cache ca-certificates
COPY --from=build /usr/local/bin/vpnserver /usr/local/bin/vpnserver
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/vpnserver"]
