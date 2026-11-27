# 版本号设置：优先使用命令行 `version=v1.0` 传入的版本，否则使用 Git Tag 或默认值
VERSION ?= $(if $(filter-out undefined default,$(origin version)),$(version),$(shell git describe --tags --abbrev=0 2>/dev/null || echo "dev"))
GIT_COMMIT ?= $(shell git rev-parse --short HEAD)
BUILD_TIME ?= $(shell date -u +"%Y-%m-%d %H:%M:%S")

GO_CMD=go
# mooth 脚手架版本（模块结构 TEMPLATE_LAYOUT_V1 配套；mooth 打 tag 后升级为 tag）
MOOTH_VERSION ?= 0f44877
MOOTH_CMD=$(GO_CMD) run github.com/gomooth/mooth@$(MOOTH_VERSION)
GO_BUILD=$(GO_CMD) build
GO_BUILD_COMPRESSION=$(GO_BUILD) -ldflags="-s -w -X 'main.version=${VERSION}' -X 'main.buildTime=${BUILD_TIME}' -X 'main.gitCommit=${GIT_COMMIT}'"
BINARY_NAME=main

# 平台检测和设置
UNAME_S := $(shell uname -s)
ifeq ($(UNAME_S),Darwin)
    CURRENT_OS = darwin
    BINARY_NAME = main
else ifeq ($(UNAME_S),Linux)
    CURRENT_OS = linux
    BINARY_NAME = main
else
    CURRENT_OS = windows
    BINARY_NAME = main.exe
endif

build:
	$(GO_BUILD) -ldflags="-X 'main.version=${VERSION}' -X 'main.buildTime=${BUILD_TIME}' -X 'main.gitCommit=${GIT_COMMIT}'" -o $(BINARY_NAME) ./cmd/server

# 构建当前平台
build\:linux:
	#CGO_ENABLED=1 CC=x86_64-linux-musl-gcc CGO_LDFLAGS="-static" GOOS=linux GOARCH=amd64 $(GO_BUILD_COMPRESSION) -o $(BINARY_NAME) && upx $(BINARY_NAME)
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO_BUILD_COMPRESSION) -o $(BINARY_NAME) ./cmd/server && upx $(BINARY_NAME)
	mkdir -p .dist .qa.dist
	mv $(BINARY_NAME) .dist
	cp -p .dist/$(BINARY_NAME) .qa.dist

docker:
	docker build . -t server-api:0.0.1

# 脚手架：生成新领域模块（例：make new-module name=order faces=user,admin,job）
new-module:
	$(MOOTH_CMD) new-module $(name) --faces $(or $(faces),user)

# 脚手架：给既有模块补面（例：make add-face name=order face=consumer）
add-face:
	$(MOOTH_CMD) add-face $(name) --face $(face)

# 脚手架：面内生成业务域（例：make gen-api module=order client=user domain=product endpoint=all）
gen-api:
	$(if $(client),,$(error client 未提供（user|admin|openapi）))
	$(if $(module),,$(error module 未提供))
	$(MOOTH_CMD) gen-api -c $(client) -m $(module) $(if $(domain),-d $(domain)) $(if $(endpoint),-e $(endpoint))

# 脚手架：从 SQL 生成数据层五件套（例：make gen-repo module=order db=platform sql=schema.sql tables=products）
# sql 与 tables 均必填：缺任一 mooth 会进交互式询问（表选择/SQL 输入）；--sql-content 场景请直调 mooth
gen-repo:
	$(if $(module),,$(error module 未提供))
	$(if $(db),,$(error db 未提供))
	$(if $(sql),,$(error sql= 未提供（SQL 文件路径）))
	$(if $(tables),,$(error tables= 未提供（逗号分隔）))
	$(MOOTH_CMD) gen-repo -m $(module) -d $(db) -s $(sql) -t $(tables) $(if $(cache),--cache) $(if $(overwrite),--overwrite)

# 清理构建产物
clean:
	rm -rf .dist .qa.dist $(BINARY_NAME) $(BINARY_NAME).exe
