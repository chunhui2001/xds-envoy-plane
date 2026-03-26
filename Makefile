### 当前 Makefile 文件物理路径
ROOT_DIR:=$(shell dirname $(realpath $(firstword $(MAKEFILE_LIST))))

APP_NAME 	?=xds-envoy
zone 		?=UTC
#zone 		?=Asia/Shanghai

CGO_ENABLED ?=0
GOPROXY 	?=go env -w GO111MODULE=on && go env -w GOPROXY=https://goproxy.cn,direct

.PHONY: logs

tw:
	npx tailwindcss -i ./src/input-index.css -o ./RichMedias/output-index.css $(w)
	@#npx tailwindcss -i ./src/input-als.css -o ./RichMedias/output-als.css $(w)

update_deps:
	@echo "✅ 1. 查看当前可升级依赖"
	go list -u -m all

	@echo "✅ 2. 更新所有依赖到最新兼容版本"
	go get -u ./...

	@echo "✅ 3. 清理未使用的依赖"
	go mod tidy

	@echo "✅ 4. 完成！当前依赖版本："
	go list -m all

vet:
	go vet ./...

fmt:
	@#goimports -w .
	go fmt ./...

run: fmt
	TZ=$(zone) go run -trimpath . -c ./config/bootstrap.yaml

Built1:
	env GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 $(GOPROXY) && go build -trimpath -o ./dist/$(APP_NAME)-darwin-amd64 ./main.go

Built2:
	env GOOS=linux  GOARCH=amd64 CGO_ENABLED=1 $(GOPROXY) && go build -trimpath -buildvcs -ldflags "-s -w" -o ./dist/$(APP_NAME)-linux-amd64 ./main.go

Build:
	docker run --platform linux/amd64 --rm -it -v $(PWD):/app:rw --name build_$(APP_NAME) chunhui2001/ubuntu_25.10:golang_1.26 /bin/bash -c 'cd /app && make -f Makefile Built2' -m 4g
	@#docker run --platform linux/amd64 -dit -v $(PWD):/app:rw --name build_$(APP_NAME) chunhui2001/ubuntu_25.10:golang_1.26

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

envoy_run:
	@#envoy -c ~/workspace/docker-image/debian13/debian13.envoy-1.36.x/envoy-xds.yaml --log-level debug --component-log-level upstream:trace,connection:trace
	envoy -c ~/workspace/docker-image/debian13/debian13.envoy-1.36.x/envoy-xds.yaml --log-level info
	@#envoy -c ~/workspace/docker-image/debian13/debian13.envoy-1.36.x/envoy-xds-docker.yaml --log-level info
	@#envoy -c ~/workspace/docker-image/debian13/debian13.envoy-1.36.x/envoy-xds.yaml --log-level debug

ngrok_run:
	ngrok start --config=./ngrok.yml xds_plane

ssl_sni:
	openssl s_client -connect $(name):443 -servername $(name)

test1:
	go clean -testcache
	go test -v -run TestEnvoyProxy_* ./
	@#go test -v -run TestEnvoyProxy_10000_WaitingXDs ./
	@#go test -v -run TestEnvoyProxy_10010_HttpORG ./
	@#go test -v -run TestEnvoyProxy_10010_EnvoySite ./
	@#go test -v -run TestEnvoyProxy_10011_Zero4Go1 ./
	@#go test -v -run TestEnvoyProxy_10011_Ws ./
	@#go test -v -run TestEnvoyProxy_10012_Grpc ./
	@#go test -v -run TestEnvoyProxy_10005_Zero4rs ./
	@#go test -v -run TestEnvoyProxy_10013_Zero4rs ./

test2:
	go clean -testcache
	go test -v -run TestZero4Go1Info_RateLimit_WithHeader ./

test3:
	go clean -testcache
	go test -v -run TestZero4Go1Info_RateLimit_WithUserIdNoPlan ./

test4:
	go clean -testcache
	go test -v -run TestZero4Go1Info_RateLimit_WithUserIdAndPlan ./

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
