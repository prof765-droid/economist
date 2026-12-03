FROM golang:1.27-alpine

# build-base (gcc, musl-dev) нужен для go test -race: детектору гонок требуется cgo.
# Остались на Alpine, а не перешли на Debian-образ: race на musl/arm64 проверен
# заведомой гонкой (фича 22). Если после обновления Go он сломается, test-rates
# упадёт с ошибкой сборки, тогда менять базу на golang:1.27.
RUN apk add --no-cache build-base

# Готовый бинарник, а не go install и не tool в go.mod: так советуют авторы,
# сборка из исходников подтягивает другие версии зависимостей.
# Dependabot эту версию не обновит, обновлять вручную. Единственное место версии:
# CI (.github/workflows/ci.yml, job rates) читает её отсюда. Имя ARG не менять без правки CI.
ARG GOLANGCI_LINT_VERSION=v2.15.0
RUN wget -qO- https://raw.githubusercontent.com/golangci/golangci-lint/${GOLANGCI_LINT_VERSION}/install.sh \
    | sh -s -- -b /usr/local/bin ${GOLANGCI_LINT_VERSION}

WORKDIR /app
