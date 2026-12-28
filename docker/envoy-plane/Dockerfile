# syntax=docker/dockerfile:1
# xds-envoy-plane runtime image for plane-a / plane-b / scale / rls
# docker build --pull=false -f docker/envoy-plane/Dockerfile -t xds-envoy-plane:plane .

FROM chunhui2001/debian_13.10:go-1.26.5 AS builder

WORKDIR /src

ENV GOPATH=/go \
    GOMODCACHE=/go/pkg/mod \
    GOCACHE=/root/.cache/go-build \
    GOPROXY=https://goproxy.cn,https://goproxy.io,direct \
    GOTOOLCHAIN=auto \
    CGO_ENABLED=0 \
    GOOS=linux

ARG APP_NAME=xds-envoy-plane
ARG GIT_HASH=N/a
ARG COMMITER=N/a
ARG BUILD_TIME=

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -ldflags "-s -w -X xds-envoy-plane/pkg/cli.Name=${APP_NAME} -X xds-envoy-plane/pkg/cli.Author=${COMMITER} -X xds-envoy-plane/pkg/cli.Commit=${GIT_HASH} -X xds-envoy-plane/pkg/cli.Time=${BUILD_TIME}" -o /out/xds-envoy-plane ./main.go

FROM chunhui2001/debian_13.10:zh-CN

LABEL org.opencontainers.image.title="xds-envoy-plane"

WORKDIR /app/xds-envoy-plane

ENV WORK_ROOT=/app/xds-envoy-plane \
    TZ=Asia/Shanghai

COPY --from=builder /out/xds-envoy-plane /app/xds-envoy-plane/xds-envoy-plane
COPY views ./views
COPY RichMedias ./RichMedias
COPY META-INF ./META-INF
COPY config/bootstrap-plane-docker.yaml ./config/bootstrap-plane.yaml

RUN mkdir -p logs

ENTRYPOINT ["/app/xds-envoy-plane/xds-envoy-plane"]
CMD ["-c", "./config/bootstrap-plane.yaml"]
