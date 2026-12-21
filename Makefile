DOCKER ?= docker

.PHONY: up test down

# Воркер ждёт локальный образ раннера именно с этим тегом.
up:
	$(DOCKER) build -t async-code-runner:dev ./runner
	$(DOCKER) compose up -d --build --wait

test: up
	$(DOCKER) compose run --rm tests

down:
	$(DOCKER) compose down