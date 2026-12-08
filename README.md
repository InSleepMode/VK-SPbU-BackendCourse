# Movie API (`catalog-service`)

Сервис на Go с HTTP и gRPC API для работы с каталогом фильмов. PostgreSQL используется как основное хранилище данных, а Redis - для поиска по обратному индексу и кэширования ответов `/search`.

## Логика запуска приложения

1. Подключение к PostgreSQL и автоматическое накатывание SQL-миграций через `goose`.
2. Синхронизация проходит по всем фильмам.
3. Подключение к Redis, очищает старый кэш поиска и строит обратный индекс по всем фильмам из PostgreSQL.
4. Запускаются gRPC- и HTTP-серверы.

## Адрес API и основные эндпоинты

* **Базовый адрес HTTP API:** `http://localhost:8080`
* **Swagger UI:** `http://localhost:8080/swagger/index.html`
* **gRPC API:** `localhost:50051`

Обязательные HTTP-ручки:
* `GET /load-movies?from=N&to=M` - загрузка диапазона фильмов со стенда (возвращает JSON-массив).
* `GET /last-movie` - получение последнего сохранённого фильма (возвращает JSON-объект).
* `GET /search?q=...` - поиск фильмов по названию и режиссёру (возвращает JSON-массив, при отсутствии совпадений - `[]`).

## Переменные окружения

- `DATABASE_URL` - строка подключения к PostgreSQL.
- `REDIS_ADDR` - адрес Redis в формате `host:port`, без пароля (по умолчанию `localhost:6379`).
- `MOVIE_BASE_URL` - базовый URL внешнего фильм-стенда (по умолчанию `https://homeworksite.site`).
- `HTTP_ADDR` - адрес HTTP-сервера (по умолчанию `:8080`).
- `GRPC_ADDR` - адрес gRPC-сервера (по умолчанию `:50051`).

## Запуск и остановка через Docker Compose

1. Запуск всего стека (`catalog-service`, PostgreSQL, Redis) со сборкой образа:
```bash
docker compose up --build
```

2. Запуск с переопределением адреса внешнего стенда `MOVIE_BASE_URL`:
```bash
MOVIE_BASE_URL=https://homeworksite.site docker compose up --build
```

3. Остановка и удаление контейнеров:
```bash
docker compose down
```

## Развёртывание в Kubernetes (Minikube)

1. Запуск локального кластера и сборка образа во внутренний реестр Minikube:
```bash
minikube start
minikube image build -t catalog-service:1.0.0 .
```

2. Применение всех манифестов из папки `k8s/` (`ConfigMap`, `Secret`, PostgreSQL, Redis, `Deployment` и `Service`):
```bash
kubectl apply -f k8s/
```

3. Изменение числа реплик приложения:
```bash
kubectl scale deployment/catalog-service --replicas=3
kubectl get pods
```

4. Проброс портов `Service` на локальную машину:
```bash
kubectl port-forward svc/catalog-service 8080:8080 50051:50051
```

### Пример успешного запроса при двух готовых репликах

Состояние подов в кластере (`replicas: 2` у `catalog-service`):
```text
$ kubectl get pods
NAME                               READY   STATUS    RESTARTS       AGE
catalog-service-547dff9bd5-6rfw2   1/1     Running   0              3d8h
catalog-service-547dff9bd5-dltk7   1/1     Running   6 (3d8h ago)   3d12h
postgres-78c58fdf5b-rd2gk          1/1     Running   1 (3d8h ago)   3d12h
redis-5d85cc97f8-t6f2j             1/1     Running   1 (3d8h ago)   3d12h
```

Запрос к HTTP API через `Service`:
```text
$ curl -i http://localhost:8080/last-movie
HTTP/1.1 200 OK
Content-Type: application/json
Date: Tue, 08 Dec 2026 15:03:34 GMT
Content-Length: 189

{"id":31426,"title":"Severn, la voix de nos enfants","year":2010,"director":"Jean-Paul Jaud","genre":null,"duration_minutes":null,"wikidata_id":null,"poster_image_url":null,"ratings":null}
```

## Поиск и структура данных в Redis
- **Токенизация:** индексируются названия фильмов (`title`) и режиссёры (`director`).
- **Обратный индекс (`index:word:<слово>`):** хранится в Redis как множество (`Set`), содержащее `id` фильмов, в которых встречается это слово. Ключи индекса хранятся бессрочно (без TTL), а структура `Set` исключает дубли при повторной индексации.
- **Многословный поиск:** реализован по логике **AND**. Для всех слов из запроса `q` в Redis вычисляется пересечение множеств `id` командой `SINTER`, после чего по найденным идентификаторам фильмы зачитываются из PostgreSQL.
- **Кэш ответов (`cache:search:<запрос>`):** успешный JSON-ответ `/search` сохраняется в Redis как строка с TTL **3600 секунд** (1 час). Повторный запрос с тем же `q` отдаётся напрямую из Redis без обращения к PostgreSQL, TTL при чтении не обновляется. Ошибки `400` и `500` не кэшируются. При перезапуске сервиса и пересборке индекса старый кэш удаляется.

## Примеры HTTP-запросов

Поиск по названию без учёта регистра:
```bash
curl -i "http://localhost:8080/search?q=SOLARIS"
```

Поиск по режиссёру (несколько слов, пересечение по AND):
```bash
curl -i "http://localhost:8080/search?q=Andrei%20Tarkovsky"
```

Запрос без совпадений (вернёт `200 OK` и пустой массив `[]`):
```bash
curl -i "http://localhost:8080/search?q=nonexistentmovie123"
```

Пустой или состоящий из пробелов запрос (вернёт `400 Bad Request`):
```bash
curl -i "http://localhost:8080/search?q=%20%20"
```

## Локальный запуск без Docker

1. Убедиться, что локально запущены PostgreSQL (порт `5432`) и Redis (порт `6379`).
```bash
brew services start postgresql@<ваша версия>
brew services start redis
```
2. Из корня репозитория запустить приложение:
```bash
DATABASE_URL="postgres://<логин:пароль>@localhost:5432/postgres?sslmode=disable" \
REDIS_ADDR="localhost:6379" \
go run ./cmd/app
```

## Веб-интерфейс поиска

Помимо JSON API сервис предоставляет простой HTML-интерфейс на `html/template`

1. После запуска приложения откройте в браузере главную страницу с поисковой формой: **`http://localhost:8080/`** (`GET /`).
2. Введите запрос в поле поиска (например, `Solaris` или `Tarkovsky`) и отправьте форму - браузер перейдёт на страницу HTML-результатов (`GET /results?q=...`), где отобразятся найденные фильмы и их метаданные (`genre`, `duration_minutes`, `wikidata_id`, `poster_image_url`, `ratings`) либо сообщение об отсутствии результатов.

### Демонстрация работы веб-интерфейса

https://github.com/user-attachments/assets/1668c6de-3bd3-4bb0-a030-e1797a15e654

## Запуск тестов и проверка покрытия

Запуск всех юнит тестов
```bash
go test -race ./...
```

Замер общего покрытия кода по всему репозиторию (команда автопроверки):
```bash
go test -coverpkg=./... -coverprofile=coverage.out ./...
go tool cover -func=coverage.out | tail -n 1
rm -f coverage.out
```

```
=== RUN   TestHTTPServer_HandleIndex
--- PASS: TestHTTPServer_HandleIndex (0.00s)
=== RUN   TestHTTPServer_HandleUISearch
=== RUN   TestHTTPServer_HandleUISearch/empty_query
=== RUN   TestHTTPServer_HandleUISearch/usecase_error
=== RUN   TestHTTPServer_HandleUISearch/success
--- PASS: TestHTTPServer_HandleUISearch (0.00s)
    --- PASS: TestHTTPServer_HandleUISearch/empty_query (0.00s)
    --- PASS: TestHTTPServer_HandleUISearch/usecase_error (0.00s)
    --- PASS: TestHTTPServer_HandleUISearch/success (0.00s)
=== RUN   TestHTTPServer_JSONHandlers
=== RUN   TestHTTPServer_JSONHandlers/usecase_error
=== RUN   TestHTTPServer_JSONHandlers/success
=== RUN   TestHTTPServer_JSONHandlers/empty_query
=== RUN   TestHTTPServer_JSONHandlers/usecase_error#01
=== RUN   TestHTTPServer_JSONHandlers/success#01
--- PASS: TestHTTPServer_JSONHandlers (0.00s)
    --- PASS: TestHTTPServer_JSONHandlers/usecase_error (0.00s)
    --- PASS: TestHTTPServer_JSONHandlers/success (0.00s)
    --- PASS: TestHTTPServer_JSONHandlers/empty_query (0.00s)
    --- PASS: TestHTTPServer_JSONHandlers/usecase_error#01 (0.00s)
    --- PASS: TestHTTPServer_JSONHandlers/success#01 (0.00s)
=== RUN   TestHTTPServer_HandleLoadMovies
=== RUN   TestHTTPServer_HandleLoadMovies/load-movies_invalid-from
=== RUN   TestHTTPServer_HandleLoadMovies/load-movies_invalid-to
=== RUN   TestHTTPServer_HandleLoadMovies/load-movies_invalid-range
=== RUN   TestHTTPServer_HandleLoadMovies/usecase_error
=== RUN   TestHTTPServer_HandleLoadMovies/success
--- PASS: TestHTTPServer_HandleLoadMovies (0.00s)
    --- PASS: TestHTTPServer_HandleLoadMovies/load-movies_invalid-from (0.00s)
    --- PASS: TestHTTPServer_HandleLoadMovies/load-movies_invalid-to (0.00s)
    --- PASS: TestHTTPServer_HandleLoadMovies/load-movies_invalid-range (0.00s)
    --- PASS: TestHTTPServer_HandleLoadMovies/usecase_error (0.00s)
    --- PASS: TestHTTPServer_HandleLoadMovies/success (0.00s)
PASS
coverage: 82.2% of statements
```