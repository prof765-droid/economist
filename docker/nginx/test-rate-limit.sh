#!/bin/sh
# Функциональный тест лимита nginx на /api/rate/ (дизайн 9.2). Юнит-тестом
# его не проверить: лимит живёт в конфиге nginx, а не в коде. Запуск —
# make test-nginx и job nginx в CI. Нужен только Docker.
#
# Бэкенд не нужен: limit_req срабатывает раньше proxy_pass, поэтому без
# сервиса rate запросы в пределах лимита получают 502, но счётчик тратят
# так же, как с ним.
set -eu

cd "$(dirname "$0")/../.."

base=http://localhost:8080
url=$base/api/rate/list
burst=20
total=30

fail() {
    echo "ОШИБКА: $*" >&2
    exit 1
}

# restart, а не reload: reload сохраняет счётчики зоны, и тест после
# открытой страницы /rates начинал бы с израсходованным лимитом.
docker compose --progress quiet up -d nginx
docker compose --progress quiet restart nginx
docker compose exec -T nginx nginx -t 2>&1 | grep -q 'test is successful' \
    || fail 'nginx -t не прошёл'
echo 'nginx -t: ok'

# Ждём готовности запросами на /, а не на /api/rate/: они не тратят лимит.
i=0
until [ "$(curl -s -o /dev/null -w '%{http_code}' "$base/")" != 000 ]; do
    i=$((i + 1))
    [ "$i" -lt 50 ] || fail 'nginx не ответил за 10 секунд'
    sleep 0.2
done

# Первые 1 + burst запросов проходят: nodelay отвечает на всплеск сразу.
n=1
while [ "$n" -le $((burst + 1)) ]; do
    code=$(curl -s -o /dev/null -w '%{http_code}' "$url")
    [ "$code" != 429 ] || fail "запрос $n из $((burst + 1)) получил 429, лимит строже burst=$burst"
    n=$((n + 1))
done
echo "запросы 1–$((burst + 1)) — не 429: ok"

# Остальные до total — отказы. Проверяем последний: даже если CI медленный
# и за время цикла освободилось место-другое (1 в секунду), к 30-му его нет.
while [ "$n" -lt "$total" ]; do
    curl -s -o /dev/null "$url"
    n=$((n + 1))
done

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
code=$(curl -s -D "$tmp/headers" -o "$tmp/body" -w '%{http_code}' "$url")

# 429, а не 503 по умолчанию: иначе фронт решит, что сервис упал.
[ "$code" = 429 ] || fail "запрос $total: статус $code, want 429"
grep -qi '^content-type: application/problem+json' "$tmp/headers" \
    || fail "запрос $total: Content-Type не application/problem+json"
# Retry-After обязателен: из него фронт (toApiError) берёт время ожидания.
grep -qi '^retry-after: 1' "$tmp/headers" \
    || fail "запрос $total: нет Retry-After: 1"
body=$(cat "$tmp/body")
[ "$body" = '{"type":"about:blank","title":"Too Many Requests","status":429}' ] \
    || fail "запрос $total: тело $body"
echo "запрос $total — 429, problem+json, Retry-After: 1: ok"
