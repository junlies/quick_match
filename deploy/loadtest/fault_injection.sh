#!/usr/bin/env sh
set -eu

COMPOSE="docker compose -f deploy/loadtest/docker-compose.yml"

echo "inject kafka restart"
$COMPOSE restart kafka

echo "inject postgres restart"
$COMPOSE restart postgres

echo "inject redis stop/start"
$COMPOSE stop redis
$COMPOSE start redis

echo "restart order/match/settle processes according to local process manager"
echo "run reconciliation and export differences"
