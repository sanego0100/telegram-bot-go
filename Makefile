.DEFAULT_GOAL := help

CMD_PATH       := ./cmd/bot

GO             := go
DOCKER         := docker
COMPOSE        := $(DOCKER) compose
DOCKER_TIMEOUT := 5

KUBECTL        := kubectl
K8S_DIR        := k8s
K8S_NS         := tg-ytdlp-bot

IMAGE_REPO     ?= telegram-bot-go
IMAGE_TAG      := v0.1.0
IMAGE          := $(IMAGE_REPO):$(IMAGE_TAG)

.PHONY: help env check-env docker-check \
        test run \
        up down logs update-ytdlp \
        k8s-env k8s-deploy k8s-delete k8s-logs k8s-status

help: ## Показать список доступных команд
	@awk 'BEGIN {FS = ":.*##"; printf "Использование: make <цель>\n\n"} /^[a-zA-Z0-9_-]+:.*?##/ { printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

env: ## Создать .env из .env.example (если еще не существует)
	@if [ ! -f .env ]; then \
		cp .env.example .env && echo "Создан .env — заполните TELEGRAM_BOT_TOKEN"; \
	else \
		echo ".env уже существует"; \
	fi

check-env:
	@test -f .env || (echo "Ошибка: файл .env не найден. Выполните 'make env' и заполните его." && exit 1)

docker-check:
	@timeout $(DOCKER_TIMEOUT) $(DOCKER) info >/dev/null

# --- Локальная разработка (Go) ---

test: ## Запустить юнит-тесты
	$(GO) test -v ./...

run: check-env ## Запустить бота локально (требуются локальные yt-dlp и ffmpeg)
	$(GO) run $(CMD_PATH)

# --- Docker Compose ---

up: check-env docker-check ## Собрать образ и запустить бота в фоне
	$(COMPOSE) up -d --build

down: docker-check ## Остановить и удалить контейнер
	$(COMPOSE) down

logs: docker-check ## Смотреть логи бота в реальном времени
	$(COMPOSE) logs -f --tail=100

update-ytdlp: check-env docker-check ## Пересобрать образ без кэша для обновления yt-dlp и перезапустить бота
	$(COMPOSE) build --no-cache
	$(COMPOSE) up -d

# --- Kubernetes ---

k8s-env: check-env
	@tr -d '\r' < .env > $(K8S_DIR)/.env
	@chmod 600 $(K8S_DIR)/.env

k8s-deploy: docker-check k8s-env ## Собрать образ, применить манифесты и перезапустить деплоймент
	$(DOCKER) build -t $(IMAGE) .
	$(KUBECTL) apply -k $(K8S_DIR)
	$(KUBECTL) -n $(K8S_NS) set image deployment/tg-ytdlp-bot tg-ytdlp-bot=$(IMAGE)
	$(KUBECTL) -n $(K8S_NS) rollout restart deployment -l app.kubernetes.io/name=tg-ytdlp-bot

k8s-delete: k8s-env ## Удалить ресурсы бота из Kubernetes
	$(KUBECTL) delete -k $(K8S_DIR)

k8s-logs: ## Смотреть логи пода в Kubernetes
	$(KUBECTL) -n $(K8S_NS) logs -f -l app.kubernetes.io/name=tg-ytdlp-bot --tail=100

k8s-status: ## Показать статус ресурсов в Kubernetes
	$(KUBECTL) -n $(K8S_NS) get all,configmap,secret
