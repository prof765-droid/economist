# Economist — правила проекта

## Обзор проекта

Ипотечный калькулятор: аннуитетный и дифференцированный график платежей, сохранение расчёта и ссылка «Поделиться». Учебный pet-проект для портфолио: важны не только результат, но и обоснованность решений.

| Часть | Стек |
|---|---|
| Бэкенд | PHP 8.5, Symfony 7.4 (без шины и ORM), Doctrine DBAL 4 + Migrations, brick/math |
| Фронтенд | React 19, TypeScript 7, Vite 8, react-router 8, react-hook-form + Zod 4, CSS Modules |
| Инфраструктура | Docker Compose: php-fpm, nginx, node, PostgreSQL 18 |
| Качество | PHPUnit 13, PHPStan `max`, PHP-CS-Fixer, Deptrac, Vitest 5, Testing Library, oxlint |
| CI | GitHub Actions (`.github/workflows/ci.yml`), Dependabot |

Языки: код и идентификаторы — английские; комментарии, сообщения пользователю, коммиты, README и названия тестов фронта — русские.

## Архитектура

```
backend/src/
├── Domain/Mortgage/              чистый PHP: Money, Credit/, Schedule/, Calculator/, Calculation/
├── Application/Mortgage/<Сценарий>/   Command + Handler
├── Infrastructure/Persistence/   DbalCalculationRepository, CalculationMapper
└── UI/Http/                      Controller/, Request/, Response/, ExceptionListener, RateLimitListener
backend/migrations/               SQL-миграции руками
backend/tests/{Unit,Integration,Functional}/   зеркалят структуру src/
frontend/src/
├── api/        client.ts (все запросы и ApiError), types.ts (зеркало DTO бэка)
├── schema/     Zod-схема формы
├── lib/        чистые функции: money, format, term, decimalMask, errorMessage
├── components/ и pages/   компонент + *.module.css + *.test.tsx рядом
└── routes.tsx  список маршрутов (его же используют тесты)
docker/  compose.yaml  Makefile
docs/    в .gitignore: дизайн и план, в чистом клоне их нет
```

Путь HTTP-запроса:

```
Request DTO (формат) → Command → Handler → CreditTerms::create() (бизнес-правила) → MortgageCalculator → Response DTO
```

Ключевые решения — их не менять без обсуждения:

- **Слои.** Зависимости направлены к домену, правила — в `backend/deptrac.yaml`. Domain и Application не знают про Symfony и SQL (исключения — `symfony/uid`, `psr/clock`). Теги стратегий поэтому настроены в `services.yaml`, а не атрибутами.
- **Без шины.** Контроллер вызывает `$handler->handle($command)` напрямую. `GetCalculationHandler` обходится без Command: его единственный параметр — `Uuid`.
- **Без ORM.** SQL — только в `DbalCalculationRepository`, перевод строка ⇄ объект — только в `CalculationMapper`.
- **График не хранится.** В таблице `calculation` лежат только параметры, `GET` пересчитывает график. Поэтому изменение формул меняет и уже сохранённые расчёты.
- **Два POST** вместо одного с флагом: `/api/mortgage/calculate` и `/api/calculations`. Вход общий — `CalculateMortgageRequest`.
- **Ошибки** — только RFC 9457 Problem Details, их собирает `ExceptionListener`. Контроллеры исключения не ловят: добавляй новый тип в его `match`.

Рецепт «новый тип погашения»: значение в `RepaymentType`, класс с `PaymentScheduleCalculator` (тег навесится сам), значения в `frontend/src/api/types.ts`, `schema/mortgageForm.ts`, `lib/format.ts`. Сам `MortgageCalculator` не меняется.

## Команды

Всё выполняется в контейнерах, PHP и Node на хосте не нужны. Запускай из корня репозитория.

```bash
make build          # образ, composer install, npm ci, миграции dev-БД; нужен после clone, pull, правки Dockerfile
make up             # контейнеры; в сеть не ходит, схему БД не трогает
make down
make sh             # shell в контейнере php
make fix            # автоисправление стиля PHP
make lint           # PHP-CS-Fixer, PHPStan, Deptrac, lint:container, oxlint, tsc
make test-db        # создать тестовую БД и применить миграции
make test           # PHPUnit + Vitest
```

У `build`, `up`, `test`, `lint` есть половинки `-backend` и `-frontend`. Отдельно: `make phpstan`, `make deptrac`.

```bash
docker compose exec php bin/console doctrine:migrations:generate   # новая пустая миграция
docker compose exec php bin/console doctrine:migrations:migrate -n # применить к dev-БД
docker compose exec php composer require vendor/package
docker compose exec node npm install package
docker compose exec node npm run build
docker compose exec postgres psql -U user -d economist_db
```

Адреса: http://localhost:8080 (приложение), `/api/doc` (Swagger UI), `/api/doc.json` (OpenAPI). nginx — единственный опубликованный порт: `/api/` идёт в php, остальное — в Vite.

## Тестирование

```bash
docker compose exec php vendor/bin/phpunit --testsuite unit        # также integration, functional
docker compose exec php vendor/bin/phpunit --filter AnnuityCalculatorTest
docker compose exec node npx vitest run src/lib/money.test.ts
```

`make test*` работает через `docker compose exec`, поэтому контейнеры должны быть запущены (`make up`). Перед первым прогоном PHPUnit нужен `make test-db`.

**Бэкенд**

| Набор | Что проверяет | База класса |
|---|---|---|
| `Unit` | домен, handler'ы, маппер, listener; основная масса | `TestCase` |
| `Integration` | настоящий PostgreSQL и контейнер; транзакцию откатывает dama | `KernelTestCase` |
| `Functional` | HTTP: коды, тела, заголовки | `ApiTestCase` |

- Функциональные тесты наследуй от `App\Tests\Functional\ApiTestCase`: он чистит счётчики лимитера и даёт `requestJson()`, `validParameters()`.
- Классы тестов `final`, имена — `testSavesCalculationWithTimeFromClock`, ассерты через `self::`, наборы — `#[DataProvider]` с ключами-описаниями.
- Время фиксируй через `MockClock`, а не `new \DateTimeImmutable()` в коде.
- **Эталоны графиков считаются независимо от кода** (Python Decimal, сверка с `PMT`), ход расчёта записан в docblock теста (см. `AnnuityCalculatorTest`). Если тест упал, сначала ищи ошибку в коде. Подгонять эталон под вывод кода нельзя.
- Новый POST проверяй и на отказ в не-JSON: `nonJsonPayloads()` + `assertNonJsonIsRejected()`.

**Фронтенд**

- Тест лежит рядом с кодом: `money.ts` → `money.test.ts`.
- `globals: false`: импортируй `test`, `expect`, `vi` из `vitest`.
- Плоские `test('срок в месяцах уходит как есть', ...)` без `describe`, названия на русском.
- API мокай через `vi.spyOn(globalThis, 'fetch')`. `Response` читается один раз, поэтому на каждый вызов нужен новый (`mockFetch` в `CalculatorPage.test.tsx`).
- Элементы ищи по роли и подписи: `getByRole`, `getByLabelText`. Действия — через `userEvent`.
- Маршруты проверяй через настоящий `routes` из `routes.tsx`, а не через его копию.

## Стиль кода

Форматирование PHP проверяет PHP-CS-Fixer (`@Symfony`), типы — PHPStan. Ниже только то, что они не проверяют.

**PHP**

- Классы по умолчанию `final readonly`. Контроллеры — `final class` c `private readonly` (родитель `AbstractController` не readonly).
- Значимые объекты с правилами создаются фабрикой при приватном конструкторе: `Money::of()`, `InterestRate::of()`, `CreditTerms::create()`.
- Геттеры — `getX()`, в том числе в Command. Публичные свойства только у Request/Response DTO.
- Имена: `<Сценарий>Command`, `<Сценарий>Handler`, `<Сценарий>Controller` (один `__invoke`), `<Имя>Request`, `<Имя>Response`. Case'ы enum — `UPPER_CASE`.
- Домен группируй по понятиям (`Credit/`, `Schedule/`), а не по типам (`Entity/`, `Service/`).
- Имя роута — FQCN контроллера: `#[Route('/api/calculations', name: self::class, methods: ['POST'])]`.
- Доменные исключения — со статической фабрикой или данными (`CalculationNotFoundException::withId($id)`), в `@throws` указан итоговый HTTP-код: `(→ 422 в UI)`.
- Границы проверок: Request DTO — только формат (поле есть, похоже на число, дата существует); лимиты и округление — только `CreditTerms`.
- `mixed` из DBAL не приводи вслепую: проверяй тип и бросай исключение, как `CalculationMapper::string()`.

**TypeScript / React**

Форматтера нет, поэтому стиль держи вручную: без точек с запятой, одинарные кавычки, 2 пробела, trailing comma в многострочных конструкциях.

- Только именованные экспорты: `export function ShareLink(...)`. Исключение — `App.tsx`.
- Пропсы — `interface Props` перед компонентом; один проп можно описать прямо в сигнатуре: `{ schedule }: { schedule: Payment[] }`. Импорт типов — `import type`.
- Стили — CSS Module компонента (`import styles from './X.module.css'`). Цвета и отступы — только токены из `src/index.css` (`var(--space-3)`, `var(--color-accent)`).
- `fetch` вызывается только в `api/client.ts`. Компоненты получают `ApiError` и переводят её в текст через `errorMessage()`.
- Промисы из обработчиков — через `void`: `onClick={() => void share()}`.
- Даты API форматируй строковыми операциями, без `Date`: он сдвигает часовой пояс.

**Комментарии**

Объясняют «почему», а не «что», включая отвергнутый вариант. Пример из `Money.php`: `// Проверяем после округления: '-0.001' округлится до '0.00' — это ноль, а не долг.` Ссылки вида `(дизайн 4.1)` ведут на раздел `docs/01. project-design.md`.

## Подводные камни

**Деньги и точность**

- Деньги и ставка — **строки** на всём пути: JSON → `Money` → `NUMERIC` → JSON. `float`, `Number()`, `parseFloat` для них запрещены. На фронте сравнение — через `toCents()` (BigInt), отображение — через `formatMoney()`.
- Правила округления определяют эталоны: `Money` — 2 знака `HalfUp` при создании, месячная ставка — 10 знаков, проценты округляются каждый месяц, последний платёж корректирующий. Изменение любого из них меняет все графики.
- Ветка `min($balance)` в `AnnuityCalculator` — намеренная страховка: при текущих лимитах она не срабатывает и тестом не покрыта. Не удаляй её как мёртвый код.
- Дату платежа считай через `CreditTerms::getPaymentDate()`, от даты начала. `modify('+1 month')` превращает 31 января в 3 марта.

**Правила, которые дублируются вручную**

Кодогенерации между бэком и фронтом нет. При изменении лимита или текста ошибки правь всё вместе: `CreditTerms` (источник правды), `CalculateMortgageRequest`, `frontend/src/schema/mortgageForm.ts`, тесты, таблицу лимитов в README. При изменении полей API — ещё `frontend/src/api/types.ts` и `DOMAIN_TO_API_FIELD` в `ExceptionListener`. Тексты сообщений на бэке и фронте должны совпадать дословно.

**Symfony**

- Новый POST: обязательно `#[MapRequestPayload(acceptFormat: 'json')]`. Без него принимаются HTML-формы и XML, а форму браузер отправляет с чужого сайта без preflight.
- Лимитер привязан к имени роута строкой в `services.yaml` (`RateLimitListener`, `$limiters`). При переименовании контроллера лимит молча отключится, поймает это только `RateLimitTest`.
- `symfony/lock` у лимитера не убирай: без него при параллельных запросах лимит не держится (замер: 93 из 150 при лимите 60). `LOCK_DSN=flock` работает в пределах одного хоста.
- `GET /api/calculations/{id}` принимает только UUID v7, остальное — 404 на уровне роутинга.
- Новый value object вне `Credit/` и `Schedule/` добавь в `exclude` в `services.yaml`.
- Приватный сервис без потребителей удаляется из контейнера, и `self::getContainer()->get()` в тесте упадёт, пока его никто не использует.
- Новая внешняя библиотека в `src/`: добавь слой и правило в `deptrac.yaml`, иначе `--fail-on-uncovered` уронит проверку.

**Swagger**

`nelmio/api-doc-bundle` и `swagger-php` стоят в `require-dev`, бандлы включены только в `dev` и `test`. На контроллерах используй стандартный `OA\Response`: собственный атрибут-наследник уронит сборку контейнера в prod. `swagger-php` держим на `^6.0`, в Dependabot major-обновление игнорируется: nelmio 5.13 не поддерживает 7.x.

**База и миграции**

- ORM нет, поэтому `doctrine:migrations:diff` не работает: пиши SQL руками в `generate`-миграции.
- Применяй миграцию к обеим БД: `migrate -n` для dev и `make test-db` для тестовой (суффикс `_test`).
- `make up` миграции не запускает. Если после `git pull` пропала таблица или колонка, запусти `make build`.
- `fromRow` снова проходит через `CreditTerms::create()`, поэтому ужесточение лимитов может сломать чтение уже сохранённых строк. Для такого изменения нужен отдельный план.

**Окружение**

- `node_modules` лежит в именованном volume, на хосте каталог пуст. `npm install` выполняй только в контейнере.
- `make phpstan` сначала прогревает dev-кэш: PHPStan читает XML контейнера. Прямой запуск без прогрева работает с устаревшим контейнером.
- `make up-backend` без node: на `/` будет `502`, это ожидаемо.
- `make lint` и `make test` не покрывают весь CI: только там идут `composer audit`, `npm audit` и `npm run build`.
- В `.env` и `.env.dev` лежат только dev-значения, настоящие секреты коммитить нельзя.

**Процесс**

- Изменения, затрагивающие дизайн, сначала обсуди: варианты, рекомендация и причина. Решение записывается в `docs/01. project-design.md` только после согласия — решение, почему, что отвергнуто.
- Объясняй «почему», а мелкие решения принимай вместе с пользователем по ходу фичи. Заранее расписывать их в плане не нужно.
- README описывает только текущее состояние: без roadmap и планов. Новое дописывай по факту.
- Ветки от `master`: `feature/NN-slug`, `fix/NN-slug`. Коммит, merge и push — только по прямой просьбе.
- Операции на сайте GitHub (PR, Actions, настройки) пользователь делает сам: давай пошаговые инструкции, `gh auth login` не предлагай.
- Перед завершением работы запусти `make lint` и `make test`.

Формат коммита — заголовок `NN-feature-slug`, **обязательно пустая строка**, тело на русском о причинах изменения, пустая строка, `Co-Authored-By`:

```
fix-14-json-only

Оба POST принимали XML и HTML-формы, хотя контракт — только JSON: ...

Co-Authored-By: ...
```

После коммита проверь `git log -1 --format=%s`: команда должна вернуть только заголовок. Запушенный master исправляется только через force push, а его без согласия пользователя делать нельзя.
