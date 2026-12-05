PHP = docker compose exec php
PHP_RUN = docker compose run --rm php
NODE = docker compose exec node
NODE_RUN = docker compose run --rm node
RATE = docker compose exec rate
RATE_RUN = docker compose run --rm rate

.PHONY: build build-backend build-frontend build-rate up up-backend up-frontend up-rate down sh sh-rate test-db test test-backend test-frontend test-rate test-nginx lint lint-backend lint-frontend lint-rate fix fix-rate audit-rate phpstan deptrac

build: build-backend build-frontend build-rate

build-backend:
	docker compose build php
	$(PHP_RUN) composer install
	$(PHP_RUN) bin/console doctrine:migrations:migrate -n --allow-no-migration

build-frontend:
	$(NODE_RUN) npm ci

# Базы rate живут в общем контейнере Postgres, а образ сам создаёт только
# POSTGRES_DB (economist_db). Поэтому создаём их здесь, если их нет: повторный
# make build безопасен, как doctrine:database:create --if-not-exists у PHP.
# Тестовую базу мигрирует сам go test (TestMain в internal/storage).
build-rate:
	docker compose build rate
	$(RATE_RUN) go mod download
	docker compose up -d --wait postgres
	for db in rate_db rate_db_test; do \
		docker compose exec -T postgres psql -U user -d postgres -tAc "SELECT 1 FROM pg_database WHERE datname = '$$db'" | grep -q 1 \
			|| docker compose exec -T postgres createdb -U user $$db; \
	done
	$(RATE_RUN) go run ./cmd/rate migrate

up: up-backend up-frontend up-rate

up-backend:
	docker compose up -d php nginx

up-frontend:
	docker compose up -d node nginx

up-rate:
	docker compose up -d rate nginx

down:
	docker compose down

sh:
	$(PHP) sh

sh-rate:
	$(RATE) sh

test-db:
	$(PHP) bin/console doctrine:database:create --env=test --if-not-exists
	$(PHP) bin/console doctrine:migrations:migrate --env=test -n --allow-no-migration

test: test-backend test-frontend test-rate test-nginx

test-backend:
	$(PHP) vendor/bin/phpunit

test-frontend:
	$(NODE) npm test

test-rate:
	$(RATE) go test -race ./...

# Лимит nginx на /api/rate/: шлёт запросы через localhost:8080, как браузер.
# Перезапускает nginx, чтобы обнулить счётчики, — на секунду прерывает dev-сессию.
test-nginx:
	docker/nginx/test-rate-limit.sh

lint: lint-backend lint-frontend lint-rate

lint-backend:
	$(PHP) composer validate --strict --no-check-publish
	$(PHP) vendor/bin/php-cs-fixer fix --dry-run --diff
	$(MAKE) phpstan
	$(MAKE) deptrac
	$(PHP) bin/console lint:container

lint-frontend:
	$(NODE) npm run lint
	$(NODE) npm run typecheck

# go vet отдельно не запускаем: его анализаторы уже идут в golangci-lint как линтер govet.
lint-rate:
	$(RATE) go mod tidy -diff
	$(RATE) golangci-lint run ./...

fix:
	$(PHP) vendor/bin/php-cs-fixer fix

fix-rate:
	$(RATE) golangci-lint fmt ./...

# Как composer audit, не входит в lint: ходит в сеть за базой уязвимостей.
audit-rate:
	$(RATE) go tool govulncheck ./...

phpstan:
	$(PHP) bin/console cache:warmup --env=dev
	$(PHP) vendor/bin/phpstan analyse --memory-limit=1G

deptrac:
	$(PHP) vendor/bin/deptrac analyse --config-file=deptrac.yaml --fail-on-uncovered --no-progress
