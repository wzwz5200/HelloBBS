# syntax=docker/dockerfile:1
FROM golang:1.26-alpine AS build

ENV CGO_ENABLED=0 \
    GOPROXY=https://goproxy.cn,direct

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN go build -o /out/server ./cmd/server \
    && go build -o /out/worker ./cmd/worker \
    && go build -o /out/migrate ./cmd/migrate \
    && go build -o /out/initadmin ./cmd/initadmin

FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app
COPY --from=build /out/ /usr/local/bin/

EXPOSE 8080
CMD ["/usr/local/bin/server"]
