# File Storage Service (FSS)

Простое веб-приложение для управления файлами: загрузка, просмотр, скачивание и удаление. Метаданные хранятся в PostgreSQL, сами файлы на диске сервера.

## Стек

- **Backend:** Go 1.27, [chi](https://github.com/go-chi/chi) (роутинг), [pgx](https://github.com/jackc/pgx) (PostgreSQL)
- **БД:** PostgreSQL 16
- **Frontend:** чистый HTML/CSS/JS (без сборки)
- **Контейнеризация:** Docker, Docker Compose

## Структура проекта

.
├── cmd/server/ # точка входа
├── internal/
│ ├── config/ # конфигурация из env
│ ├── db/ # подключение к PostgreSQL (с retry)
│ ├── models/ # структуры данных
│ ├── repository/ # слой работы с БД
│ ├── handlers/ # HTTP-хендлеры
│ └── storage/ # работа с файловой системой
├── web/ # frontend (HTML/CSS/JS)
├── resources/schema.sql # схема БД (применяется автоматически при первом старте)
├── Dockerfile # multi-stage сборка
├── docker-compose.yml
├── .env.example
└── README.md



## Быстрый старт

### Требования

- Docker Desktop (или Docker Engine + Compose v2)
- Свободный порт **8081** на хосте (или измените проброс портов в `docker-compose.yml`)

### Запуск

```bash
# 1. Клонировать репозиторий
git clone https://github.com/XZaB1/fss.git
cd fss

# 2. Создать .env из примера
cp .env.example .env
# (Windows PowerShell: Copy-Item .env.example .env)

# 3. Поднять сервисы
docker compose up --build


После старта:

Веб-интерфейс: http://localhost:8081

API: http://localhost:8081/api/files

При первом запуске PostgreSQL автоматически выполнит resources/schema.sql и создаст таблицу file_metadata.

Чтобы ОСТАНОВИТЬ:

docker compose down            # остановить, данные сохранить
docker compose down -v         # остановить и удалить volume с БД (сброс)

Примеры
bash
# Список файлов
curl http://localhost:8081/api/files

# Загрузка
curl -F "files=@document.pdf" -F "files=@image.png" http://localhost:8081/api/files

# Скачивание
curl -OJ http://localhost:8081/api/files/1/download

# Удаление
curl -X DELETE -H "Content-Type: application/json" -d "[1,2]" http://localhost:8081/api/files
Ответ на DELETE:

json
{
  "deleted": [1, 2],
  "errors": { "3": "not found" }
}
Операция не прерывается, если какой-то ID не найден — ошибка возвращается для конкретного ID.

Тесты
bash
go test ./...
С подробным выводом:

bash
go test -v ./...