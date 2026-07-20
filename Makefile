### 当前 Makefile 文件物理路径
ROOT_DIR:=$(shell dirname $(realpath $(firstword $(MAKEFILE_LIST))))

APP_NAME 	?=xds-envoy-plane
# zone 		?=UTC
zone 		?=Asia/Shanghai
GIT_HASH 	?=$(shell git rev-parse HEAD)
COMMITER 	?=$(shell git log -1 --pretty=format:'%ae')
TIME 		?=$(shell date +%s)
BUILD_IMAGE 	?=chunhui2001/debian_13.10:go-1.26.5
TARGETARCH  ?=$(shell uname -m)

CGO_ENABLED ?=0
GOPROXY 	?=go env -w GO111MODULE=on && go env -w GOPROXY=https://goproxy.io,https://goproxy.cn,direct
BS_VERSION  ?=5.3.8

.PHONY: logs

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

run: fmt
	TZ=$(zone) go run -trimpath . -c ./config/bootstrap.yaml

Built1:
	env GOOS=darwin GOARCH=$(TARGETARCH) CGO_ENABLED=0 $(GOPROXY) && go build -trimpath -buildvcs -ldflags "-s -w -X xds-envoy-plane/pkg/cli.Name=$(APP_NAME) -X xds-envoy-plane/pkg/cli.Author=$(COMMITER) -X xds-envoy-plane/pkg/cli.Commit=$(GIT_HASH) -X xds-envoy-plane/pkg/cli.Time=$(TIME)" -o ./dist/$(APP_NAME)-darwin-amd64 ./main.go

Built2:
	env GOOS=linux  GOARCH=$(TARGETARCH) CGO_ENABLED=1 $(GOPROXY) && go build -trimpath -buildvcs -ldflags "-s -w -X xds-envoy-plane/pkg/cli.Name=$(APP_NAME) -X xds-envoy-plane/pkg/cli.Author=$(COMMITER) -X xds-envoy-plane/pkg/cli.Commit=$(GIT_HASH) -X xds-envoy-plane/pkg/cli.Time=$(TIME)" -o ./dist/$(APP_NAME)-linux-amd64 ./main.go

Build0:
	docker rm -f build_$(APP_NAME) >/dev/null 2>&1 && \
	docker run --platform linux/$(TARGETARCH) -dit -v $(PWD):/app:rw --entrypoint="top" -P --name build_$(APP_NAME) $(BUILD_IMAGE) >/dev/null 2>&1

Bundle:
	docker exec -it build_$(APP_NAME) /bin/bash -c 'cd /app && make -f Makefile Built2' -m 16g

Build:
	docker run --platform linux/$(TARGETARCH) --rm -it -v $(PWD):/app:rw --name build_$(APP_NAME) $(BUILD_IMAGE) /bin/bash -c 'cd /app && make -f Makefile Built2' -m 8g

### 通过容器启动
up:
	docker rm -f $(APP_NAME) >/dev/null 2>&1
	docker-compose -f docker-compose.yml up -d
	docker logs -f $(APP_NAME)

### 查看程序日志
logs:
	docker logs -f --tail 1000 $(APP_NAME)

serve:
	TZ=$(zone) ./dist/$(APP_NAME)-darwin-amd64 -c ./config/bootstrap.yaml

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
