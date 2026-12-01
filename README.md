# Async Task Service

HTTP-сервис на Go для асинхронного выполнения пользовательского кода. Клиент отправляет код, сразу получает ID задачи и по нему запрашивает статус и вывод программы. Поддерживаются Python и C с компиляторами GCC и Clang.

## Как проходит задача

1. После регистрации и входа API выдаёт токен сессии. PostgreSQL хранит учётную запись с хешем пароля, Redis связывает токен с ID пользователя.
2. По `POST /task` API сохраняет задачу в PostgreSQL со статусом `in_progress` и отправляет её в RabbitMQ.
3. Воркер читает очередь. Для каждой задачи он создаёт отдельный контейнер из общего образа `async-code-runner:dev`. Внутри запускается Python или компилируется и запускается программа на C. Раннер собирает `stdout` и `stderr` и удаляет контейнер.
4. Воркер отправляет вывод по внутреннему `POST /commit`. API сохраняет его и меняет статус на `ready`, после чего воркер подтверждает сообщение в RabbitMQ.

## Локальный запуск

Нужны запущенный Docker с Linux-контейнерами и Docker Compose. Выполняйте команды из корня репозитория.

```sh
make up
```

Без GNU Make, например в PowerShell, выполните те же шаги отдельными командами.

```sh
docker build -t async-code-runner:dev ./runner
docker compose up -d --build --wait
```

Первая команда собирает образ для пользовательского кода. Вторая запускает сервисы и ждёт их готовности. Сервис `migrate` применяет схему PostgreSQL и завершается.

## Первый запрос через Swagger

Откройте [Swagger UI](http://localhost:8000/swagger/index.html).

1. Вызовите `POST /register` с новым `username` и `password`.
2. Передайте те же данные в `POST /login` и скопируйте значение `token` из ответа.
3. Нажмите **Authorize** и введите `Bearer <token>` целиком, со словом `Bearer` и пробелом.
4. Вызовите `POST /task` с таким телом запроса.

   ```json
   {
     "language": "python",
     "code": "print(1 + 1)"
   }
   ```

5. Подставьте `task_id` из ответа в `GET /status/{task_id}`. Когда статус станет `ready`, вызовите `GET /result/{task_id}`. Для этого примера ответ будет `{"result":"2\n"}`.

В поле `language` можно указать `python`, `gcc` или `clang`. Если запросить результат раньше, API вернёт `202 Accepted`.

## Метрики и дашборд

- [Prometheus Targets](http://localhost:9090/targets) показывает, доступны ли метрики API и воркера.
- В [Grafana](http://localhost:3000/d/hw4-codeprocessor/codeprocessor) дашборд **CodeProcessor** подключается автоматически. Локальный вход по умолчанию — `admin` / `grafana-local`. Пароль для первого запуска можно задать через `GRAFANA_ADMIN_PASSWORD`.
- Гистограмма `codeprocessor_task_execution_duration_seconds` измеряет время работы раннера по трансляторам. Нужно отправить несколько задач, чтобы увидеть данные.

## Где искать код

| Путь | За что отвечает |
| --- | --- |
| [main.go](main.go) | Запуск API, подключения и HTTP-маршруты |
| [internal/handler](internal/handler) | Разбор запросов, HTTP-ответы и проверка токенов |
| [internal/service](internal/service) | Регистрация, вход и работа с задачами |
| [internal/domain](internal/domain) и [internal/repository](internal/repository) | Модели, интерфейсы хранилищ и реализации для PostgreSQL и Redis |
| [internal/queue](internal/queue) | Формат задания и публикация в RabbitMQ |
| [internal/cmd/codeprocessor](internal/cmd/codeprocessor) | Воркер, команды запуска для языков и метрики |
| [internal/runner](internal/runner) и [runner/Dockerfile](runner/Dockerfile) | Жизненный цикл контейнера и образ с трансляторами |
| [migrations](migrations) и [monitoring](monitoring) | Схема PostgreSQL, настройки Prometheus и Grafana |

## Тесты и остановка

```sh
make test
```

Команда поднимает проект и запускает интеграционные тесты из [test_api.py](test_api.py). Если проект уже запущен, достаточно `docker compose run --rm tests`. GitHub Actions запускает тот же `make test`.

Остановить проект можно через `make down` или `docker compose down`. Именованные тома PostgreSQL и Grafana сохраняются для следующих запусков.
