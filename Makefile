define log
	printf "\033[34m*** %s\033[0m\n" $(1)
endef

define warn
	printf "\033[33mWarning: %s\033[0m\n" $(1)
endef

define err
	printf "\033[31mError: %s\033[0m\n" $(1)
endef

help: ## Show this help message
	@echo "Valid script operations:"
	@fgrep -h "##" $(MAKEFILE_LIST) | fgrep -v fgrep | awk '{split($$0, a, ":.*##*"); printf "\033[0;32m%-18s\033[m #%s\n", a[1], a[2]}'

#------------------#
#  Mount Services  #
#------------------#

# Compose fills $API_PORT in compose.yml from .env (dev, 8001) by default; the
# api service is prod, so its commands take their variables from .env.prod (8000).
PROD_COMPOSE = docker compose --env-file .env.prod --profile api

up: ## Launch the api locally
	$(PROD_COMPOSE) up -d --build

down: ## Stop and remove all mounted services
	$(PROD_COMPOSE) down --remove-orphans

#---------#
#  Tests  #
#---------#

test: ## Run all tests (unit + e2e, race detector) in a throwaway golang container: only Docker needed
	docker run --rm -v "$(CURDIR)/load-management":/src -w /src golang:1.27.4 go test -race -count=1 ./...

#-----------#
#  Helpers  #
#-----------#

demo: ## Replay the brief's scenario against the running api (make up first)
	./scripts/demo.sh http://localhost:$${API_PORT:-8000}

logs: ## Visualize the last 100 docker logs
	$(PROD_COMPOSE) logs api | tail -100

#-----------------#
#  Local dev      #
#-----------------#

up-dev: # Mount the container for dev purpose
	docker compose --profile dev up -d

down-dev: # Stop and remove all mounted services (for dev)
	docker compose --profile dev down --remove-orphans

zsh-mode: up-dev # hands on container terminal
	docker compose exec dev /bin/zsh

#------------------#
#  API docs        #
#------------------#

api-docs-gen: ## Generate the OpenAPI (Swagger) docs from the handlers' annotations (load-management/docs)
	cd load-management && swag fmt -d ./internal && swag init -g cmd/api/main.go -o docs --parseInternal

#------------------#
#  Generate mocks  #
#------------------#

mock-gen: # Generate mocks
	cd load-management && mockery --log-level=""

mock-clean: # Clean generated mock files
	cd load-management && find . -name mocks -type d -prune -print -exec rm -r {} +
