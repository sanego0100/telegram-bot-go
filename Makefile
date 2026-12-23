.DEFAULT_GOAL := help

APP_NAME := bot
BIN_DIR  := bin
CMD_PATH := ./cmd/bot

GO      := go
COMPOSE := docker compose
KUBECTL := kubectl
K8S_DIR := k8s
K8S_NS  := tg-ytdlp-bot

.PHONY: help env check-env tidy fmt vet test build run clean \
        up down restart logs status update-ytdlp \
        k8s-apply k8s-delete k8s-logs k8s-status

help: ## Показать список доступных команд
	@awk 'BEGIN {FS = ":.*##"; printf "Использование: make <цель>\n\n"} /^[a-zA-Z0-9_-]+:.*?##/ { printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

env: ## Создать .env из .env.example (если еще не существует)
	@if [ ! -f .env ]; then \
		cp .env.example .env && echo "Создан .env — заполните TELEGRAM_BOT_TOKEN и BOT_USERNAME"; \
	else \
		echo ".env уже существует"; \
	fi

check-env:
	@test -f .env || (echo "Ошибка: файл .env не найден. Выполните 'make env' и заполните его." && exit 1)

# --- Локальная разработка (Go) ---

tidy: ## Синхронизировать go.mod и go.sum
	$(GO) mod tidy

fmt: ## Отформатировать исходный код через gofmt
	gofmt -s -w .

vet: ## Проверить код статическим анализатором go vet
	$(GO) vet ./...

test: ## Запустить тесты с детектором гонок
	$(GO) test -v -race ./...

build: ## Собрать локальный бинарник в ./bin/bot
	@mkdir -p $(BIN_DIR)
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags="-s -w" -o $(BIN_DIR)/$(APP_NAME) $(CMD_PATH)

run: check-env ## Запустить бота локально (требуются локальные yt-dlp и ffmpeg)
	$(GO) run $(CMD_PATH)

clean: ## Удалить собранный бинарник
	rm -rf $(BIN_DIR)

# --- Docker Compose ---

up: check-env ## Собрать образ и запустить бота в фоне
	$(COMPOSE) up -d --build

down: ## Остановить и удалить контейнер
	$(COMPOSE) down

restart: check-env ## Перезапустить контейнер
	$(COMPOSE) restart

logs: ## Смотреть логи бота в реаль времени
	$(COMPOSE) logs -f --tail=100

status: ## Показать статус контейнера
	$(COMPOSE) ps

update-ytdlp: check-env ## Пересобрать образ без кэша для обновления yt-dlp и перезапустить бота
	$(COMPOSE) build --no-cache
	$(COMPOSE) up -d

# --- Kubernetes ---

k8s-apply: ## Применить Kubernetes-манифесты через Kustomize
	$(KUBECTL) apply -k $(K8S_DIR)

k8s-delete: ## Удалить ресурсы бота из Kubernetes
	$(KUBECTL) delete -k $(K8S_DIR)

k8s-logs: ## Смотреть логи пода в Kubernetes
	$(KUBECTL) -n $(K8S_NS) logs -f -l app.kubernetes.io/name=tg-ytdlp-bot --tail=100

k8s-status: ## Показать статус ресурсов в Kubernetes
	$(KUBECTL) -n $(K8S_NS) get all,configmap,secret
