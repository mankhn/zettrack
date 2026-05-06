.PHONY: build build-all run pm2-start pm2-stop test clean docker-up docker-down migrate genproto

build:
	cd modules/service && go build -o ../../bin/service ./cmd

build-all:
	@echo "Building all services for Linux (amd64)..."
	GOOS=linux GOARCH=amd64 go build -o bin/service      ./modules/service/cmd
	GOOS=linux GOARCH=amd64 go build -o bin/scheduler    ./modules/scheduler/cmd
	GOOS=linux GOARCH=amd64 go build -o bin/mailer       ./modules/mailer/cmd
	GOOS=linux GOARCH=amd64 go build -o bin/prompt       ./modules/prompt/cmd
	GOOS=linux GOARCH=amd64 go build -o bin/extractor    ./modules/extractor/cmd
	@echo "All binaries written to ./bin/"


pm2-start:
	pm2 start ecosystem.config.js

pm2-stop:
	pm2 delete ecosystem.config.js

run:
	source .env && cd modules/service && go run ./cmd

test:
	cd modules/service && go test ./...

genproto:
	@for dir in modules/*/proto; do \
		protoc --proto_path=$$dir \
			--go_out=$$dir/gen --go_opt=paths=source_relative \
			--go-grpc_out=$$dir/gen --go-grpc_opt=paths=source_relative \
			$$dir/*.proto; \
	done

up:
	docker compose up -d

down:
	docker compose down
