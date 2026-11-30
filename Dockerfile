FROM golang:1.19-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
RUN CGO_ENABLED=0 go build -o /out/linkwatch .

FROM alpine:3.16

RUN apk add --no-cache ca-certificates \
    && adduser -D -H -s /sbin/nologin linkwatch
COPY --from=build /out/linkwatch /usr/local/bin/linkwatch
COPY linkwatch.yaml /etc/linkwatch/linkwatch.yaml
USER linkwatch
EXPOSE 8090
ENTRYPOINT ["/usr/local/bin/linkwatch", "-config", "/etc/linkwatch/linkwatch.yaml"]
