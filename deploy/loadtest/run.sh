#!/usr/bin/env sh
set -eu

docker compose -f deploy/loadtest/docker-compose.yml up -d
go test ./internal/order -bench=.
go test ./internal/matchcore -bench=.
go test ./internal/settle ./internal/settlepersist -bench=.
