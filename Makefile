# Local dev clusters. All of them bind port 9092, so only one runs at a time:
# every docker-up* target stops the others first.

COMPOSE       := docker compose
DEFAULT_STACK := $(COMPOSE) -p ktea-dev -f docker/docker-compose.yml
SSL_STACK     := $(COMPOSE) -p ktea-ssl -f docker/docker-compose-ssl.yml
SCRAM_STACK   := $(COMPOSE) -p ktea-scram -f docker/docker-compose-scram.yml
OAUTH_STACK   := $(COMPOSE) -p ktea-oauthbearer -f docker/docker-compose-oauthbearer.yml

.DEFAULT_GOAL := help
.PHONY: help docker-up docker-up-ssl docker-up-scram docker-up-oauthbearer docker-down clean create-resources gen-data seed logs run run-debug demo demo-jq release

help: ## List the goals
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F ':.*## ' '{printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2}'

docker-up: ## Start the default cluster: broker, schema registry, Kafka Connect
	@$(SSL_STACK) down
	@$(SCRAM_STACK) down
	@$(OAUTH_STACK) down
	$(DEFAULT_STACK) up -d --wait

docker-up-ssl: ## Start the SSL / SASL_SSL cluster (ports 9092, 9093, 9094)
	@$(DEFAULT_STACK) down
	@$(SCRAM_STACK) down
	@$(OAUTH_STACK) down
	$(SSL_STACK) up -d --wait

docker-up-scram: ## Start Redpanda with SASL/SCRAM (admin / adminadmin)
	@$(DEFAULT_STACK) down
	@$(SSL_STACK) down
	@$(OAUTH_STACK) down
	$(SCRAM_STACK) up -d --wait

docker-up-oauthbearer: ## Start Kafka with SASL/OAUTHBEARER and a mock OIDC server on :8090
	@$(DEFAULT_STACK) down
	@$(SSL_STACK) down
	@$(SCRAM_STACK) down
	$(OAUTH_STACK) up -d --wait

docker-down: ## Stop all clusters
	$(DEFAULT_STACK) down
	$(SSL_STACK) down
	$(SCRAM_STACK) down
	$(OAUTH_STACK) down

clean: ## Stop all clusters and delete their data
	$(DEFAULT_STACK) down -v
	$(SSL_STACK) down -v
	$(SCRAM_STACK) down -v
	$(OAUTH_STACK) down -v

create-resources: ## Create topics, consumer groups and offsets on the default cluster
	$(DEFAULT_STACK) --profile kafka-init run --rm kafka-init

gen-data: ## Produce Avro, JSON and protobuf test records to the running cluster
	go run ./cmd/gen-data

# the two use different topics, so they run side by side
seed: ## Create the resources and produce the test records, in parallel
	@$(MAKE) -j2 create-resources gen-data

logs: ## Follow the logs of the running cluster
	@stack=$$($(COMPOSE) ls -q | grep -E '^ktea-(dev|ssl|scram)$$' | head -1); \
	if [ -z "$$stack" ]; then echo "no cluster running"; exit 1; fi; \
	$(COMPOSE) -p $$stack logs -f

run: ## Run ktea with the dev tag (simulated slow network)
	go run -tags dev ./cmd/ktea

run-debug: ## Run ktea with the dev tag and --debug (writes debug.log)
	go run -tags dev ./cmd/ktea --debug

demo: ## Regenerate the README demo GIF with VHS (needs make docker-up && make seed)
	./docs/demo/demo.sh

demo-jq: ## Regenerate the transformations demo GIF with VHS (needs make docker-up && make seed)
	./docs/demo/demo.sh demo-jq

release: ## Tag main with a version number and push the tag, which starts the release
	./scripts/release.sh
