PHP = docker compose exec php
PHP_RUN = docker compose run --rm php
NODE = docker compose exec node
NODE_RUN = docker compose run --rm node
RATES = docker compose exec rates
RATES_RUN = docker compose run --rm rates

.PHONY: build build-backend build-frontend build-rates up up-backend up-frontend up-rates down sh sh-rates test-db test test-backend test-frontend test-rates lint lint-backend lint-frontend lint-rates fix fix-rates audit-rates phpstan deptrac

build: build-backend build-frontend build-rates

build-backend:
	docker compose build php
	$(PHP_RUN) composer install
	$(PHP_RUN) bin/console doctrine:migrations:migrate -n --allow-no-migration

build-frontend:
	$(NODE_RUN) npm ci

build-rates:
	docker compose build rates
	$(RATES_RUN) go mod download

up: up-backend up-frontend up-rates

up-backend:
	docker compose up -d php nginx

up-frontend:
	docker compose up -d node nginx

up-rates:
	docker compose up -d rates nginx

down:
	docker compose down

sh:
	$(PHP) sh

sh-rates:
	$(RATES) sh

test-db:
	$(PHP) bin/console doctrine:database:create --env=test --if-not-exists
	$(PHP) bin/console doctrine:migrations:migrate --env=test -n --allow-no-migration

test: test-backend test-frontend test-rates

test-backend:
	$(PHP) vendor/bin/phpunit

test-frontend:
	$(NODE) npm test

test-rates:
	$(RATES) go test -race ./...

lint: lint-backend lint-frontend lint-rates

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
lint-rates:
	$(RATES) go mod tidy -diff
	$(RATES) golangci-lint run ./...

fix:
	$(PHP) vendor/bin/php-cs-fixer fix

fix-rates:
	$(RATES) golangci-lint fmt ./...

# Как composer audit, не входит в lint: ходит в сеть за базой уязвимостей.
audit-rates:
	$(RATES) go tool govulncheck ./...

phpstan:
	$(PHP) bin/console cache:warmup --env=dev
	$(PHP) vendor/bin/phpstan analyse --memory-limit=1G

deptrac:
	$(PHP) vendor/bin/deptrac analyse --config-file=deptrac.yaml --fail-on-uncovered --no-progress
