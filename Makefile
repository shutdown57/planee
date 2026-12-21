.PHONY: dev stop logs generate check verify
dev:
	docker compose up --build -d
stop:
	docker compose stop
logs:
	docker compose logs -f api web
generate:
	cd api && sqlc generate
check:
	cd api && go test ./...
	cd web && npm run typecheck && npm run test:help && npm run build && npm run test:help -- --build
verify:
	bash scripts/verify.sh
