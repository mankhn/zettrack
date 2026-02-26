.PHONY: build run test clean docker-up docker-down migrate genproto

build:
	cd modules/service && go build -o ../../bin/service ./cmd

run:
	source .env && cd modules/service && go run ./cmd

test:
	cd modules/service && go test ./...

genproto-mailer:
	protoc --proto_path=modules/mailer/proto \
		--go_out=modules/mailer/proto/gen --go_opt=paths=source_relative \
		--go-grpc_out=modules/mailer/proto/gen --go-grpc_opt=paths=source_relative \
		email.proto


up:
	docker-compose up -d

down:
	docker-compose down

logs:
	docker-compose logs -f postgres

migrate:
	@echo "Running migrations..."
	@for file in migrations/*.sql; do \
		echo "Applying $$file..."; \
		docker exec -i subscription-db psql -U postgres -d subscription < $$file; \
	done
	@echo "Migrations completed!"
