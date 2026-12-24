up:
	docker compose -f docker/docker-compose.yml -f docker/docker-compose.override.yml up --build

down:
	docker compose -f docker/docker-compose.yml -f docker/docker-compose.override.yml down
