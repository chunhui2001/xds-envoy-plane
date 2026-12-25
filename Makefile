### 当前 Makefile 文件物理路径
ROOT_DIR:=$(shell dirname $(realpath $(firstword $(MAKEFILE_LIST))))

APP_NAME 	?=xds-envoy-plane
# zone 		?=UTC
zone 		?=Asia/Shanghai
GIT_HASH 	?=$(shell git rev-parse HEAD)
COMMITER 	?=$(shell git log -1 --pretty=format:'%ae')
TIME 		?=$(shell date +%s)
BUILD_IMAGE 	?=chunhui2001/debian_13.10:go-1.26.5

# # 本机: darwin/arm64；容器内: linux/arm64（Linux uname -m 是 aarch64）
TARGETARCH  ?=$(shell uname -m)
SERVE_ARCH  := $(TARGETARCH)
SERVE_OS    := $(shell uname -s | tr '[:upper:]' '[:lower:]')
LD_FLARGS 	:=-s -w -X xds-envoy-plane/pkg/cli.Name=$(APP_NAME) -X xds-envoy-plane/pkg/cli.Author=$(COMMITER) -X xds-envoy-plane/pkg/cli.Commit=$(GIT_HASH) -X xds-envoy-plane/pkg/cli.Time=$(TIME)
DIST_NAME 	:=$(APP_NAME)-$(SERVE_OS)-$(TARGETARCH)

echo0:
	echo $(DIST_NAME)
# ifeq ($(SERVE_ARCH),aarch64)
# SERVE_ARCH := arm64
# endif
# ifeq ($(SERVE_ARCH),x86_64)
# SERVE_ARCH := amd64
# endif

CGO_ENABLED ?=0
# goproxy.io 在 Docker Desktop 里经常 DNS 超时；Go 对网络错误不会换下一个 proxy（只在 404/410 时才会）。
# 国内构建把 goproxy.cn 放前面。check-deps.sh 同样优先它。
GOPROXY 	?=go env -w GO111MODULE=on && go env -w GOPROXY=https://goproxy.cn,https://goproxy.io,direct
BS_VERSION  ?=5.3.8

.PHONY: logs check-deps

envoy_run_delta:
	# envoy --concurrency 1 -c ./config/bootstrap-delta-ads.yaml --log-level info
	envoy --concurrency 1 -c ./config/envoy-delta-https.yaml --log-level info

scss:
	@#https://choices-js.github.io/Choices/
	@#cp ./node_modules/choices.js/public/assets/styles/choices.min.css ./RichMedias/choices.js/
	@#cp ./node_modules/choices.js/public/assets/styles/choices.css.map ./RichMedias/choices.js/
	@#cp ./node_modules/choices.js/public/assets/styles/choices.css ./RichMedias/choices.js/

	@#cp ./node_modules/bootstrap/scss/_reboot.scss src/
	@#cp ./node_modules/bootstrap/scss/_variables.scss src/
	@#cp ./node_modules/choices.js/public/assets/scripts/choices.min.js ./RichMedias/choices.js/
	@#cp ./node_modules/bootstrap/dist/js/bootstrap.bundle.min.js ./RichMedias/bootstrap.bundle-$(BS_VERSION).min.js
	@#cp ./node_modules/bootstrap/dist/js/bootstrap.bundle.min.js.map ./RichMedias/bootstrap.bundle-$(BS_VERSION).min.js.map
	npx sass ./src/bootstrap.scss ./RichMedias/bootstrap-$(BS_VERSION).css --load-path=node_modules --load-path=src --quiet-deps --silence-deprecation import
	ls -alh ./RichMedias/bootstrap*

tw:
	npx tailwindcss -i ./src/input-index.css -o ./RichMedias/output-index.css $(w)
	npx tailwindcss -i ./src/input-als.css -o ./RichMedias/output-als.css $(w)
	npx tailwindcss -i ./src/input-add-cluster.css -o ./RichMedias/output-add-cluster.css $(w)
	npx tailwindcss -i ./src/input-add-route.css -o ./RichMedias/output-add-route.css $(w)
	npx tailwindcss -i ./src/input-upstream.css -o ./RichMedias/output-upstream.css $(w)

### 删除所有缓存的依赖包
# clear modcache
clear:
	go clean --modcache
	rm -rf `go env GOPATH`/bin/$(APP_NAME)
	@#rm -rf `go env GOPATH`/bin/*
	rm -rf dist gin-bin
	docker image prune -a -f

# 只检测 go.mod 最新版本（含不兼容主版本），不改文件
check-deps:
	$(GOPROXY) && ./check-deps.sh

udeps:
	@echo "✅ 1. 查看当前可升级依赖"
	$(GOPROXY) && go list -u -m all

	@echo "✅ 2. 更新所有依赖到最新兼容版本"
	$(GOPROXY) && go get -u ./...
	@#go get -u -d ./...

	@# 一次性清除所有上述缓存, 一个绝对纯净的环境
	@#go clean -cache -modcache -testcache -fuzzcache

	@# Go 没有内置“一键升级到所有最新 Major Version”的命令。
	@# go install github.com/oligot/go-mod-upgrade@latest
	@#@ go-mod-upgrade
	@#
	@# 查看版本
	@# go list -m --versions github.com/envoyproxy/go-control-plane

	@# 查看文档
	@# go doc github.com/envoyproxy/go-control-plane/envoy/config/route/v3

	@echo "✅ 3. 清理未使用的依赖"
	$(GOPROXY) && go mod tidy

	@echo "✅ 4. 完成！当前依赖版本："
	$(GOPROXY) && go list -m all

vet:
	go vet ./...

fmt:
	@#goimports -w .
	go fmt ./...

# 控制面。docker-compose-rls 时保持 sidecar_server_port_rls 注释，rls-cluster 指向 127.0.0.1:18303-18305
run-plane: fmt
	TZ=$(zone) go run -trimpath . -c ./config/bootstrap-plane.yaml

# 本机拆分 RLS（:18503）。容器拆分用 make up-rls
run-rls: fmt
	TZ=$(zone) go run -trimpath . -c ./config/bootstrap-rls.yaml

Built2:
	env GOOS=$(SERVE_OS) GOARCH=$(TARGETARCH) CGO_ENABLED=1 $(GOPROXY) && go build -trimpath -buildvcs -ldflags "$(LD_FLARGS)" -o ./dist/$(DIST_NAME) ./main.go

Build:
	docker run --platform linux/$(TARGETARCH) --rm -it -v $(PWD):/app:rw --name build_$(APP_NAME) $(BUILD_IMAGE) /bin/bash -c 'cd /app && make -f Makefile Built2' -m 8g

Build0:
	docker rm -f build_$(APP_NAME) >/dev/null 2>&1 && \
	docker run --platform linux/$(TARGETARCH) -dit -v $(PWD):/app:rw --entrypoint="top" -P --name build_$(APP_NAME) $(BUILD_IMAGE) >/dev/null 2>&1

Bundle:
	docker exec -it build_$(APP_NAME) /bin/bash -c 'cd /app && make -f Makefile Built2' -m 16g

### 通过容器启动（固定 a/b）
up-plane:
	docker-compose -f docker-compose-plane-scale.yml down >/dev/null 2>&1
	docker rm -f xds-envoy-plane xds-envoy-plane-a xds-envoy-plane-b >/dev/null 2>&1
	docker-compose -f docker-compose-plane.yml up -d
	docker-compose -f docker-compose-plane.yml logs -f

### I10：服务名 xds-envoy-plane --scale=2（Docker DNS 多 A 记录）
up-plane-scale:
	docker-compose -f docker-compose-plane.yml down >/dev/null 2>&1
	docker rm -f xds-envoy-plane xds-envoy-plane-a xds-envoy-plane-b >/dev/null 2>&1
	docker-compose -f docker-compose-plane-scale.yml up -d --scale xds-envoy-plane=2
	docker-compose -f docker-compose-plane-scale.yml logs -f

up-rls:
	docker rm -f xds-envoy-rls-01 xds-envoy-rls-02 xds-envoy-rls-03 >/dev/null 2>&1
	docker-compose -f docker-compose-rls.yml up -d
	docker logs -f xds-envoy-rls-01

serve-plane:
	TZ=$(zone) ./dist/$(DIST_NAME) -c ./config/bootstrap-plane.yaml

serve-rls:
	TZ=$(zone) ./dist/$(DIST_NAME) -c ./config/bootstrap-rls.yaml

echo:
	echo $(shell uname -m)

### 查看程序日志
logs:
	docker logs -f --tail 1000 $(APP_NAME)

lsof:
	@#netstat -anv | grep $(p)
	lsof -i tcp:$(p)

ngrok_run:
	ngrok start --config=./ngrok.yml xds_plane

br0:
	@~/workspace/docker-image/dip.sh

ssl_sni:
	openssl s_client -connect $(name):443 -servername $(name)

test1:
	go clean -testcache
	@#go test -v -run TestEnvoyProxy_* ./
	@#go test -v -run TestEnvoyProxy_8000_AddZero4Go ./
	@#go test -v -run TestEnvoyProxy_8000_AddZero4Rs ./
	@#go test -v -run TestEnvoyProxy_8000_AddZero4GoGrpc ./
	go test -v -run TestEnvoyProxy_19873_AddInfuraMainnetListener ./

test2:
	go clean -testcache
	@#go test -v -run TestEnvoyProxy_* ./
	go test -v -run TestEnvoyProxy_8000_Zero4GoWebsocket ./
	go test -v -run TestEnvoyProxy_8000_Zero4RsWebsocket ./
	go test -v -run TestEnvoyProxy_8000_SolanaWebsocket ./

diff:
	git diff -U999999 origin/main | diff2html -i stdin -s side -F diff.html
	@#git diff origin/master | diff2html -i stdin -s side -F diff.html

# 👉 ^ 表示它的上一个父提交。
# 这相当于“查看某个提交到底改了什么”。
diff2:
	git diff -U999999 $(c1)^ $(c1) | diff2html -i stdin -s side -F diff.html
	@#git diff $(c1)^ $(c1) | diff2html -i stdin -s side -F diff.html

diff3:
	git diff $(c1) $(c2) | diff2html -i stdin -s side -F diff.html

amend:
	git commit --amend -m "$(msg)"

run-test:
	go test ./xds_server/ -count=1 -timeout 60s -v
	#go test ./xds_server/ -count=1 -timeout 60s -v -run 'TestToken|TestLeaky|TestFixed|TestSliding|TestGCRA|TestConcurrency|TestL1|TestWindow'

BENCH_URL ?= http://localhost:18111/info
N ?= 30

.PHONY: bench-wrk bench-hey bench-hey-hot bench-tokens

# 摸吞吐（不拆状态码）
bench-wrk:
	wrk -t4 -c64 -d30s --latency $(BENCH_URL)

# 约 400 QPS：看 200 / 429（用户桶 100 + Burst 200）
bench-hey:
	hey -z 30s -q 20 -c 20 $(BENCH_URL)

# 更高速率打满
# make bench-hey-hot N=50 BENCH_URL=http://127.0.0.1:19201/info
bench-hey-hot:
	hey -z 30s -q 50 -c 50 $(BENCH_URL)

bench-ac1:
	autocannon -m GET -c 20 -d 20 -p 2 -w 2 http://localhost:19934/benchmark

# bench-ac1:
# 	autocannon -m GET -c 20 -d 20 -p 2 -w 2 http://localhost:19200/info



# autocannon -m GET -c 20 -d 20 -p 2 -w 2 \
#   -H "authorization=Bearer <your-api-key>" \
#   -H "x-user-id=12345" \
#   http://localhost:16600/

# bench-ac2:
# 	autocannon -m GET -c 20 -d 20 -p 2 -w 2 http://localhost:9200/
