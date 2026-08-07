# GoShort — технічне завдання

## 1. Загальна інформація

**Назва проєкту:** GoShort  
**Тип системи:** URL Shortener  
**Основна мова реалізації:** Go  
**Мета:** реалізувати сервіс для створення коротких URL, швидкого перенаправлення користувачів на оригінальні адреси та асинхронного збору статистики переходів.

Проєкт має бути придатним для демонстрації навичок:

- проєктування високонавантажених backend-систем;
- розробки сервісів на Go;
- роботи з MongoDB, Redis і Kafka;
- кешування;
- асинхронної обробки подій;
- graceful degradation;
- observability;
- тестування та контейнеризації.

---

## 2. Основні сценарії

Система повинна підтримувати такі сценарії:

1. Створення короткого URL для заданого довгого URL.
2. Перенаправлення користувача за коротким кодом.
3. Отримання базової статистики переходів.
4. Автоматичне припинення роботи URL після завершення строку дії.
5. Блокування або деактивація URL.
6. Робота redirect-функціональності при частковій недоступності Redis або MongoDB.

---

## 3. Функціональні вимоги

### 3.1. Створення короткого URL

Користувач передає довгий URL і, опціонально, строк дії.

Приклад запиту:

```http
POST /api/v1/urls
Content-Type: application/json
```

```json
{
  "url": "https://example.com/very/long/path",
  "expires_at": "2026-09-01T12:00:00Z"
}
```

Приклад відповіді:

```http
HTTP/1.1 201 Created
```

```json
{
  "code": "aZ4m81Qx",
  "short_url": "https://sho.rt/aZ4m81Qx",
  "target_url": "https://example.com/very/long/path",
  "created_at": "2026-08-06T09:00:00Z",
  "expires_at": "2026-09-01T12:00:00Z"
}
```

Система повинна:

- валідувати URL;
- підтримувати лише дозволені схеми, щонайменше `http` та `https`;
- генерувати короткий код;
- перевіряти колізії;
- повторювати генерацію коду при колізії;
- зберігати URL у MongoDB;
- після успішного створення прогрівати Redis;
- повертати `503 Service Unavailable`, якщо MongoDB недоступна.

### 3.2. Генерація короткого коду

Базовий варіант:

- Base62;
- довжина коду: 8 символів;
- символи: `a-z`, `A-Z`, `0-9`;
- код генерується випадково;
- поле коду є унікальним.

Не використовувати відкритий incremental ID як короткий код.

Причини:

- передбачуваність;
- можливість перебору;
- можливість приблизно оцінити кількість URL;
- ризик enumeration attack.

При колізії система повинна згенерувати новий код і повторити вставку.

### 3.3. Redirect

Приклад запиту:

```http
GET /aZ4m81Qx
```

У разі успіху:

```http
HTTP/1.1 302 Found
Location: https://example.com/very/long/path
Cache-Control: no-store
```

Допускається використання `307 Temporary Redirect`, але базовим варіантом є `302 Found`.

Система повинна:

- підтримувати лише `GET` і, за потреби, `HEAD`;
- перевіряти статус URL;
- перевіряти `expires_at`;
- не повертати redirect для заблокованого або простроченого URL;
- не чекати синхронного запису статистики;
- передавати подію переходу в асинхронний pipeline.

### 3.4. Отримання інформації про URL

```http
GET /api/v1/urls/{code}
```

Приклад відповіді:

```json
{
  "code": "aZ4m81Qx",
  "target_url": "https://example.com/very/long/path",
  "status": "active",
  "created_at": "2026-08-06T09:00:00Z",
  "expires_at": "2026-09-01T12:00:00Z"
}
```

### 3.5. Отримання статистики

```http
GET /api/v1/urls/{code}/stats
```

Приклад відповіді:

```json
{
  "code": "aZ4m81Qx",
  "clicks": 12540,
  "last_clicked_at": "2026-08-06T10:25:10Z"
}
```

Розширений варіант може містити:

- переходи по годинах;
- переходи по днях;
- країну;
- referrer domain;
- user-agent family.

### 3.6. Деактивація URL

```http
DELETE /api/v1/urls/{code}
```

або:

```http
PATCH /api/v1/urls/{code}
Content-Type: application/json
```

```json
{
  "status": "disabled"
}
```

Після деактивації необхідно:

- змінити статус у MongoDB;
- видалити запис із Redis;
- інвалідовувати локальні кеші інстансів через подію або короткий TTL.

---

## 4. Нефункціональні вимоги

### 4.1. Навантаження

Орієнтовне середнє навантаження:

- 100 000 нових URL на день;
- приблизно 1–2 створення URL за секунду;
- 10 000 000 redirect-запитів на день;
- приблизно 100–120 redirect-запитів за секунду.

Пікове навантаження:

- до 10 створень URL за секунду;
- до 10 000 redirect-запитів за секунду;
- можливі віральні URL, які генерують значну частину трафіку.

### 4.2. Продуктивність

Цільові показники:

- redirect p95: до 100 мс;
- redirect при local cache hit: бажано до 10 мс;
- створення URL p95: до 500 мс;
- статистика може бути eventually consistent;
- затримка появи статистики: до кількох хвилин.

### 4.3. Надійність

Пріоритети системи:

1. Redirect.
2. Читання інформації про URL.
3. Створення URL.
4. Запис статистики.
5. Побудова звітів.

Допускається:

- короткочасна втрата частини статистичних подій;
- невелика похибка click counter;
- тимчасове відключення створення URL при недоступності MongoDB.

Не допускається:

- повна недоступність redirect через збій статистичного pipeline;
- синхронне оновлення статистики в redirect request path;
- нескінченне очікування Redis або MongoDB.

---

## 5. Високорівнева архітектура

```text
                         ┌──────────────────────┐
Client ──► Load Balancer ──► Redirect/API Service
                         └──────────┬───────────┘
                                    │
                         ┌──────────▼───────────┐
                         │ Local TTL-LRU Cache  │
                         └──────────┬───────────┘
                                    │ miss
                         ┌──────────▼───────────┐
                         │ Redis                │
                         └──────────┬───────────┘
                                    │ miss
                         ┌──────────▼───────────┐
                         │ MongoDB              │
                         │ Source of Truth      │
                         └──────────────────────┘

Redirect/API Service ──► Kafka ──► Statistics Workers ──► Statistics DB
```

Допускається розділення на окремі сервіси:

- `shortener-api`;
- `redirect-service`;
- `stats-worker`.

Для першої версії API і redirect можуть бути одним Go-застосунком із логічним розділенням модулів.

---

## 6. Кешування

### 6.1. Стратегія

Використовується cache-aside із двома рівнями:

1. Local in-memory cache.
2. Redis.
3. MongoDB як Source of Truth.

Порядок читання:

```text
Local cache → Redis → MongoDB
```

### 6.2. Local cache

Вимоги:

- LRU або близька стратегія eviction;
- TTL для кожного запису;
- обмеження за кількістю елементів або пам’яттю;
- thread-safe реалізація;
- метрики hit/miss/eviction;
- підтримка negative cache;
- захист від stampede через `singleflight`.

Орієнтовний TTL:

- 30–60 секунд;
- для віральних URL можливий довший TTL;
- TTL не повинен перевищувати `expires_at`.

### 6.3. Redis

Вимоги:

- зберігати `code → target URL + metadata`;
- використовувати TTL;
- TTL не повинен перевищувати строк життя URL;
- підтримувати negative cache;
- короткий timeout;
- circuit breaker;
- метрики hit/miss/error/latency.

Орієнтовний TTL:

- 5–30 хвилин;
- з jitter для уникнення одночасного завершення TTL.

### 6.4. Negative caching

Для неіснуючих кодів кешувати спеціальне значення:

```text
code → NOT_FOUND
```

TTL:

- 10–30 секунд.

Необхідно уникати довгого negative cache, оскільки код теоретично може бути створений пізніше.

### 6.5. Cache stampede

Захист:

- `singleflight` у межах одного інстансу;
- TTL jitter;
- обмеження паралельних запитів до MongoDB;
- опціонально stale-while-revalidate;
- distributed lock у Redis не є обов’язковим для MVP.

---

## 7. MongoDB

### 7.1. Основна колекція

Колекція:

```text
urls
```

Приклад документа:

```json
{
  "_id": "aZ4m81Qx",
  "target_url": "https://example.com/very/long/path",
  "status": "active",
  "owner_id": "optional-user-id",
  "created_at": "2026-08-06T09:00:00Z",
  "updated_at": "2026-08-06T09:00:00Z",
  "expires_at": "2026-09-01T12:00:00Z"
}
```

`_id` використовується як short code.

### 7.2. Статуси

Підтримати:

- `active`;
- `disabled`;
- `blocked`;
- `expired`.

`expired` може визначатися динамічно через `expires_at`, без обов’язкового фізичного оновлення документа.

### 7.3. Індекси

Обов’язкові:

- `_id` — вбудований унікальний індекс;
- TTL index на `expires_at` — опціонально.

Приклад:

```javascript
db.urls.createIndex(
  { expires_at: 1 },
  { expireAfterSeconds: 0 }
)
```

Redirect-сервіс не повинен покладатися лише на TTL monitor MongoDB. `expires_at` завжди перевіряється на рівні застосунку.

### 7.4. Реплікація

Базовий варіант:

- replica set;
- primary у головній зоні;
- secondary у різних availability zones;
- опціонально secondary в іншому регіоні.

Записи:

```text
writeConcern: majority
```

Читання:

- cache miss може читатися з `primaryPreferred` або `nearest`;
- при `not found` із secondary допускається fallback-read із primary;
- після створення URL необхідно прогріти Redis.

### 7.5. Шардінг

Для MVP шардінг не є обов’язковим.

При зростанні обсягу даних:

```javascript
{ _id: "hashed" }
```

Переваги:

- рівномірний розподіл;
- точкові запити за кодом;
- відсутність монотонного hotspot.

---

## 8. Статистика та Kafka

### 8.1. Подія переходу

Приклад:

```json
{
  "event_id": "8fa1b6a0-3c2f-4e1a-9e65-0f6b9a7dbad4",
  "short_code": "aZ4m81Qx",
  "occurred_at": "2026-08-06T10:25:10Z",
  "country": "UA",
  "referrer_domain": "example.com",
  "user_agent_family": "Chrome"
}
```

Для MVP достатньо:

```json
{
  "event_id": "uuid",
  "short_code": "aZ4m81Qx",
  "occurred_at": "2026-08-06T10:25:10Z"
}
```

### 8.2. Producer

Redirect-сервіс:

- не повинен чекати синхронного запису статистики в БД;
- передає подію в bounded in-memory queue Kafka producer-а;
- після цього повертає redirect;
- при переповненні черги може втратити подію;
- повинен збільшити метрику dropped events.

Редирект має працювати навіть при недоступності Kafka.

### 8.3. Partition key

Базовий ключ:

```text
partition_key = short_code
```

Це забезпечує:

- потрапляння подій одного URL в одну partition;
- обробку одним consumer у consumer group;
- просту локальну агрегацію.

Для надзвичайно гарячих URL допускається:

```text
partition_key = short_code + shard_suffix
```

Наприклад:

```text
aZ4m81Qx:0
aZ4m81Qx:1
...
aZ4m81Qx:15
```

### 8.4. Statistics worker

Воркер повинен:

- читати події з Kafka;
- накопичувати статистику в пам’яті;
- агрегувати за `short_code` і часовим bucket;
- скидати дані в БД за таймером або розміром batch;
- робити batch UPSERT;
- commit Kafka offsets після успішного запису;
- підтримувати graceful shutdown.

Приклад bucket:

```text
short_code + hour
```

### 8.5. Семантика доставки

Базовий варіант:

- at-least-once;
- допустиме невелике завищення click counter;
- exactly-once не є вимогою MVP.

Якщо статистика використовується для billing, необхідно додати:

- дедуплікацію за `event_id`;
- idempotent writes;
- транзакційну або іншу гарантовану схему обробки.

---

## 9. Сховище статистики

Для MVP можна використати PostgreSQL або MongoDB.

Рекомендований варіант — PostgreSQL.

Таблиця:

```sql
CREATE TABLE url_stats_hourly (
    short_code      VARCHAR(16) NOT NULL,
    bucket_start    TIMESTAMPTZ NOT NULL,
    clicks          BIGINT NOT NULL DEFAULT 0,
    last_clicked_at TIMESTAMPTZ,
    PRIMARY KEY (short_code, bucket_start)
);
```

Приклад UPSERT:

```sql
INSERT INTO url_stats_hourly (
    short_code,
    bucket_start,
    clicks,
    last_clicked_at
)
VALUES ($1, $2, $3, $4)
ON CONFLICT (short_code, bucket_start)
DO UPDATE SET
    clicks = url_stats_hourly.clicks + EXCLUDED.clicks,
    last_clicked_at = GREATEST(
        url_stats_hourly.last_clicked_at,
        EXCLUDED.last_clicked_at
    );
```

---

## 10. Обробка відмов

### 10.1. Redis недоступний

Поведінка:

- local cache продовжує працювати;
- cache misses читаються з MongoDB;
- Redis швидко виключається з request path через circuit breaker;
- не чекати довгий timeout на кожному запиті;
- MongoDB secondary можуть прийняти додаткове read-навантаження;
- використовувати `singleflight`;
- обмежити concurrency до MongoDB;
- опціонально збільшити local cache TTL;
- дозволити stale-while-revalidate у контрольованих межах.

Статистичні воркери не потрібно автоматично зупиняти лише через збій Redis.

### 10.2. MongoDB недоступна

Система переходить у degraded read-only mode.

Створення URL:

```http
HTTP/1.1 503 Service Unavailable
Retry-After: 30
```

Redirect:

- local cache hit → redirect;
- Redis hit → redirect;
- local + Redis miss → `503 Service Unavailable`.

Не повертати `404` при cache miss, якщо Source of Truth недоступний.

Використовувати circuit breaker:

```text
closed → open → half-open → closed
```

Пробні запити повинні перевіряти реальне читання, а не лише TCP-доступність.

### 10.3. Kafka недоступна

Поведінка:

- redirect продовжує працювати;
- події короткочасно буферизуються у bounded queue;
- при переповненні queue події можуть втрачатися;
- збільшується метрика dropped events;
- система не повинна блокувати redirect.

### 10.4. Statistics DB недоступна

Поведінка:

- воркери припиняють commit offsets;
- Kafka накопичує backlog;
- після відновлення БД воркери продовжують обробку;
- consumer capacity після recovery має перевищувати producer rate;
- необхідно контролювати Kafka retention і вільний диск.

---

## 11. HTTP API

### 11.1. Create URL

```http
POST /api/v1/urls
```

Request:

```json
{
  "url": "https://example.com/path",
  "expires_at": "2026-09-01T12:00:00Z"
}
```

Responses:

- `201 Created`;
- `400 Bad Request`;
- `409 Conflict`;
- `429 Too Many Requests`;
- `503 Service Unavailable`.

### 11.2. Get URL metadata

```http
GET /api/v1/urls/{code}
```

Responses:

- `200 OK`;
- `404 Not Found`;
- `503 Service Unavailable`.

### 11.3. Redirect

```http
GET /{code}
```

Responses:

- `302 Found`;
- `404 Not Found`;
- `410 Gone` для простроченого URL;
- `403 Forbidden` або `404 Not Found` для заблокованого URL;
- `503 Service Unavailable` при cache miss і недоступній MongoDB.

### 11.4. Get stats

```http
GET /api/v1/urls/{code}/stats
```

Responses:

- `200 OK`;
- `404 Not Found`;
- `503 Service Unavailable`.

### 11.5. Disable URL

```http
DELETE /api/v1/urls/{code}
```

Responses:

- `204 No Content`;
- `404 Not Found`;
- `503 Service Unavailable`.

### 11.6. Liveness Probe

```http
GET /livez
```

Перевіряє, чи живий HTTP-процес Go-застосунку (k8s liveness probe). Не виконує запитів до зовнішніх залежностей.

Responses:

- `200 OK`: `{ "status": "UP" }`.

### 11.7. Readiness Probe

```http
GET /readyz
```

Перевіряє готовність екземпляра приймати мережевий трафік (k8s readiness probe).

При недоступності зовнішніх залежностей (MongoDB, Redis) сервіс підтримує **Graceful Degradation** і продовжує повертати `200 OK` зі статусом `"DEGRADED"`, дозволяючи приймати запити та обробляти їх за допомогою кєшу або фонових черг.

Responses:

- `200 OK`: Сервіс готовий до обробки трафіку (стан `"UP"` або `"DEGRADED"`). Тіло запиту містить розбивку по компонентах;
- `503 Service Unavailable`: Сервіс повністю не готовий обробляти трафік (наприклад, під час ініціалізації старту або під час проходження Graceful Shutdown).

---

## 12. Валідація та безпека

Необхідно реалізувати:

- URL parsing через стандартну бібліотеку Go;
- allowlist схем `http` і `https`;
- максимальну довжину URL;
- rate limiting для створення URL;
- rate limiting для випадкових 404-запитів;
- захист від enumeration;
- обмеження розміру HTTP body;
- timeouts для server і client;
- безпечне логування;
- відсутність повного IP у логах без потреби;
- не логувати чутливі query parameters;
- конфігурацію через environment variables;
- secret management поза кодом.

Опціонально:

- перевірка URL на malware/phishing;
- denylist доменів;
- CAPTCHA для анонімного створення;
- authentication для management API.

---

## 13. Observability

### 13.1. Метрики

HTTP:

- request count;
- request duration;
- status codes;
- active requests;
- p50/p95/p99 latency.

Cache:

- local cache hit/miss;
- Redis hit/miss;
- cache evictions;
- negative cache hits;
- stale responses;
- singleflight shared calls.

MongoDB:

- query duration;
- errors;
- pool usage;
- read preference;
- replication lag, якщо доступно.

Kafka:

- produced events;
- producer errors;
- dropped events;
- queue size;
- consumer lag;
- batch size;
- batch flush duration.

Business:

- created URLs;
- redirects;
- expired URLs;
- blocked URLs;
- top hot keys.

### 13.2. Логи

Використовувати structured logging.

Обов’язкові поля:

- timestamp;
- level;
- service;
- request_id;
- trace_id;
- short_code, якщо доречно;
- operation;
- duration;
- error code.

Не логувати повний target URL на рівні info без потреби.

### 13.3. Tracing

Опціонально для MVP, бажано для наступного етапу:

- OpenTelemetry;
- HTTP spans;
- Redis spans;
- MongoDB spans;
- Kafka producer/consumer propagation.

---

## 14. Конфігурація

Приклад змінних середовища:

```text
HTTP_ADDR=:8080
PUBLIC_BASE_URL=https://sho.rt

MONGO_URI=mongodb://...
MONGO_DATABASE=goshort
MONGO_URLS_COLLECTION=urls

REDIS_ADDR=redis:6379
REDIS_PASSWORD=
REDIS_DB=0

KAFKA_BROKERS=kafka:9092
KAFKA_CLICK_TOPIC=url-clicks
KAFKA_CONSUMER_GROUP=goshort-stats

LOCAL_CACHE_MAX_ITEMS=100000
LOCAL_CACHE_TTL=60s
REDIS_CACHE_TTL=15m
NEGATIVE_CACHE_TTL=15s

MONGO_TIMEOUT=100ms
REDIS_TIMEOUT=20ms

LOG_LEVEL=info
```

---

## 15. Структура Go-проєкту

Один із можливих варіантів:

```text
goshort/
├── cmd/
│   ├── api/
│   │   └── main.go
│   └── stats-worker/
│       └── main.go
├── internal/
│   ├── app/
│   ├── config/
│   ├── httpapi/
│   ├── redirect/
│   ├── shortener/
│   ├── stats/
│   ├── cache/
│   │   ├── local/
│   │   └── redis/
│   ├── repository/
│   │   ├── mongo/
│   │   └── postgres/
│   ├── messaging/
│   │   └── kafka/
│   ├── observability/
│   └── domain/
├── migrations/
├── deployments/
├── docker-compose.yml
├── Makefile
├── go.mod
└── README.md
```

---

## 16. Вимоги до Go-реалізації

Необхідно:

- використовувати `context.Context`;
- коректно передавати cancellation;
- налаштувати HTTP timeouts;
- реалізувати graceful shutdown;
- використовувати connection pools;
- уникати goroutine leaks;
- використовувати bounded queues;
- обробляти panic на HTTP boundary;
- мати domain errors;
- мапити domain errors у HTTP statuses;
- використовувати dependency injection через конструктори;
- не прив’язувати domain logic до MongoDB або Redis;
- додати race detector у CI;
- використовувати `go vet`;
- бажано додати linter.

---

## 17. Тестування

### 17.1. Unit tests

Покрити:

- генерацію short code;
- перевірку URL;
- TTL logic;
- expiration logic;
- cache-aside;
- negative cache;
- collision retry;
- domain errors;
- stats aggregation.

### 17.2. Integration tests

Через Testcontainers або Docker Compose:

- MongoDB;
- Redis;
- Kafka;
- PostgreSQL.

Сценарії:

- create → redirect;
- collision retry;
- cache hit/miss;
- expired URL;
- disabled URL;
- Redis unavailable;
- MongoDB unavailable;
- Kafka unavailable;
- statistics batch UPSERT;
- consumer restart до commit offset.

### 17.3. Load tests

Перевірити:

- 10 000 redirect RPS;
- один hot URL;
- багато випадкових кодів;
- cold cache;
- Redis outage;
- MongoDB recovery;
- Kafka backlog recovery.

Інструменти:

- k6;
- vegeta;
- wrk.

---

## 18. Docker та локальний запуск

Необхідно підготувати `docker-compose.yml` із сервісами:

- `api`;
- `stats-worker`;
- `mongodb`;
- `redis`;
- `kafka`;
- `postgres`;
- опціонально `prometheus`;
- опціонально `grafana`.

Команди через `Makefile`:

```text
make build
make test
make test-integration
make lint
make run
make compose-up
make compose-down
make load-test
```

---

## 19. Етапи реалізації

### Етап 1. MVP

- створення URL;
- random Base62 code;
- MongoDB;
- redirect;
- базова валідація;
- Docker Compose;
- unit tests.

### Етап 2. Кешування

- local TTL-LRU;
- Redis;
- cache-aside;
- negative caching;
- singleflight;
- cache metrics.

### Етап 3. Статистика

- Kafka producer;
- click events;
- stats worker;
- batch aggregation;
- PostgreSQL;
- stats API.

### Етап 4. Reliability

- circuit breakers;
- graceful degradation;
- Redis outage mode;
- MongoDB outage mode;
- bounded producer queue;
- retries і backoff;
- graceful shutdown.

### Етап 5. Observability

- structured logs;
- Prometheus metrics;
- tracing;
- dashboards;
- alerts.

### Етап 6. Performance

- load testing;
- profiling;
- hot-key testing;
- tuning cache size;
- tuning pools;
- Kafka partitioning;
- recovery tests.

---

## 20. Критерії готовності MVP

MVP вважається готовим, якщо:

- URL створюється через API;
- short code є унікальним;
- redirect працює;
- прострочені URL не редиректять;
- дані зберігаються в MongoDB;
- є Docker Compose;
- є unit та integration tests;
- graceful shutdown працює;
- конфігурація не зашита в код;
- README містить інструкцію запуску;
- основні помилки повертаються у стабільному JSON-форматі.

---

## 21. Формат помилки API

```json
{
  "error": {
    "code": "url_not_found",
    "message": "Short URL was not found",
    "request_id": "req-123"
  }
}
```

Приклади кодів:

- `invalid_request`;
- `invalid_url`;
- `url_not_found`;
- `url_expired`;
- `url_disabled`;
- `rate_limit_exceeded`;
- `service_unavailable`;
- `internal_error`.

---

## 22. Основні архітектурні компроміси

1. **302 + `Cache-Control: no-store`** дозволяє рахувати переходи, але не використовує браузерне або CDN-кешування redirect.
2. **Random Base62** захищає від передбачуваності, але потребує перевірки колізій.
3. **Local cache** зменшує latency і захищає Redis від hot keys, але створює eventual consistency.
4. **Redis** зменшує навантаження на MongoDB, але його outage підвищує тиск на БД.
5. **Асинхронна статистика** не впливає на redirect latency, але може мати затримку та невелику похибку.
6. **Partition key за short code** спрощує агрегацію, але може створити hot partition.
7. **MongoDB replica set** забезпечує надійність читань, але не є повноцінним multi-primary active-active рішенням.
8. **Degraded mode** дозволяє продовжувати redirect із кешів, але cache miss під час MongoDB outage повертає `503`.

---

## 23. Майбутні покращення

- custom aliases;
- user accounts;
- authentication;
- quotas;
- abuse detection;
- malware scanning;
- QR codes;
- CDN/edge redirect;
- geo-distributed redirect service;
- domain-based routing;
- billing;
- advanced analytics;
- ClickHouse для статистики;
- multi-region failover;
- cache invalidation через Kafka або Redis Pub/Sub;
- admin panel;
- OpenAPI specification;
- Kubernetes deployment;
- autoscaling;
- SLO та error budget.
