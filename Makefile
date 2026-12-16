COMPOSE := docker compose
ALL_PROFILES := --profile '*'

.PHONY: help up auth observability down ps logs

help:
	@printf '%s\n' \
	  'make up             Базовая касса' \
	  'make auth           Касса со входом через Authelia' \
	  'make observability  Защищённая касса, Prometheus и Grafana' \
	  'make ps             Состояние сервисов' \
	  'make logs           Журнал сервисов (Ctrl+C для выхода)' \
	  'make down           Остановить кассу и сохранить данные' \
	  'При запуске любого режима текущий стек проекта перезапускается.'

# Recreate the gateway and clear the temporary profile marker on mode changes.
up auth observability:
	$(COMPOSE) $(ALL_PROFILES) down
	$(COMPOSE) $(if $(filter-out up,$@),--profile $@) up --build -d
	$(COMPOSE) $(ALL_PROFILES) ps

down:
	$(COMPOSE) $(ALL_PROFILES) down

ps:
	$(COMPOSE) $(ALL_PROFILES) ps

logs:
	$(COMPOSE) $(ALL_PROFILES) logs --tail=100 -f
