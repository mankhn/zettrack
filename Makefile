.PHONY: build run test clean docker-up docker-down migrate genproto

build:
	cd modules/service && go build -o ../../bin/service ./cmd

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
	docker-compose up -d

down:
	docker-compose down

logs:
	docker-compose logs -f postgres

migrate-postgres:
	@echo "Running migrations..."
	@for file in migrations/postgres/*.sql; do \
		echo "Applying $$file..."; \
		docker exec -i subscription-db psql -U postgres -d subscription < $$file; \
	done
	@echo "Migrations completed!"
