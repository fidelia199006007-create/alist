# 基础镜像仓库，默认走国内源；官方源可改为 docker.io
ARG BASE_REGISTRY=docker.1ms.run

# ---- build stage ----
FROM ${BASE_REGISTRY}/library/golang:1.25-alpine AS builder

WORKDIR /src

# 国内网络构建时使用代理加速依赖下载
ENV GOPROXY=https://goproxy.cn,direct \
    GOSUMDB=off \
    GOTOOLCHAIN=local \
    CGO_ENABLED=0

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN go build -trimpath -ldflags="-s -w" -o /out/subscription .

# ---- runtime stage ----
FROM ${BASE_REGISTRY}/library/alpine:3.21

RUN apk add --no-cache ca-certificates tzdata
ENV TZ=Asia/Shanghai

WORKDIR /app
COPY --from=builder /out/subscription /app/subscription

VOLUME ["/app/data"]
EXPOSE 8080

ENV SUB_ADDR=:8080 \
    SUB_DB=/app/data/subscription.db

ENTRYPOINT ["/app/subscription"]
