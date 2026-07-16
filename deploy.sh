#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BASE_COMPOSE_FILE="${BASE_COMPOSE_FILE:-${ROOT_DIR}/docker_compose.yaml}"
GENERATED_DIR="${GENERATED_DIR:-${ROOT_DIR}/.deploy}"
GENERATED_COMPOSE_FILE="${GENERATED_COMPOSE_FILE:-${GENERATED_DIR}/docker-compose.symbols.yaml}"
GENERATED_SYMBOL_SQL_FILE="${GENERATED_SYMBOL_SQL_FILE:-${GENERATED_DIR}/symbols.sql}"

SYMBOLS="${SYMBOLS:-}"
IMAGE_NAME="${IMAGE_NAME:-quick_match}"
VERSION="${VERSION:-local}"
QUICK_MATCH_IMAGE="${QUICK_MATCH_IMAGE:-}"
BUILD_IMAGE="${BUILD_IMAGE:-true}"
KAFKA_BROKERS="${KAFKA_BROKERS:-kafka:9092}"
DB_DRIVER="${DB_DRIVER:-postgres}"
DB_DSN="${DB_DSN:-host=postgres user=quick_match password=quick_match dbname=quick_match port=5432 sslmode=disable TimeZone=UTC}"
LOG_LEVEL="${LOG_LEVEL:-info}"
MATCH_NODE_ID_START="${MATCH_NODE_ID_START:-1000}"
POSTGRES_USER="${POSTGRES_USER:-quick_match}"
POSTGRES_PASSWORD="${POSTGRES_PASSWORD:-quick_match}"
POSTGRES_DB="${POSTGRES_DB:-quick_match}"
SYMBOL_STATUS_FILTER="${SYMBOL_STATUS_FILTER:-TRADING}"
SEED_SYMBOLS="${SEED_SYMBOLS:-false}"
SYMBOL_PRICE_SCALE="${SYMBOL_PRICE_SCALE:-2}"
SYMBOL_QTY_SCALE="${SYMBOL_QTY_SCALE:-8}"
SYMBOL_TICK_SIZE="${SYMBOL_TICK_SIZE:-1}"
SYMBOL_LOT_SIZE="${SYMBOL_LOT_SIZE:-1}"
SYMBOL_STATUS="${SYMBOL_STATUS:-TRADING}"
DEFAULT_QUOTE_ASSET="${DEFAULT_QUOTE_ASSET:-QUOTE}"

usage() {
	cat <<'EOF'
Usage: ./deploy.sh [--version VERSION] [--build|--no-build] [up|down|restart|ps|logs|build|config|render]

Environment:
  SYMBOLS              Optional comma separated symbol override. Default: query DB.
  SYMBOL_STATUS_FILTER Comma separated DB symbol statuses. Default: TRADING
  IMAGE_NAME           Image repository/name used when QUICK_MATCH_IMAGE is unset. Default: quick_match
  VERSION              Image tag used when QUICK_MATCH_IMAGE is unset. Default: local
  QUICK_MATCH_IMAGE    Exact image used by quick_match services. Default: IMAGE_NAME:VERSION
  BUILD_IMAGE          Build service images during up/restart. Default: true
  KAFKA_BROKERS        Kafka brokers seen by containers. Default: kafka:9092
  DB_DRIVER            Database driver. Default: postgres
  DB_DSN               Database DSN for order/match/settle services.
  LOG_LEVEL            quick_match log level. Default: info
  SEED_SYMBOLS         Insert missing SYMBOLS override rows before match/settle. Default: false
  SYMBOL_PRICE_SCALE   Seeded symbol price scale. Default: 2
  SYMBOL_QTY_SCALE     Seeded symbol quantity scale. Default: 8
  SYMBOL_TICK_SIZE     Seeded symbol tick size. Default: 1
  SYMBOL_LOT_SIZE      Seeded symbol lot size. Default: 1
  SYMBOL_STATUS        Seeded symbol status. Default: TRADING

Examples:
  ./deploy.sh up
  ./deploy.sh --version 20260716184630 up
  ./deploy.sh --version 20260716184630 --no-build up
  VERSION=20260716184630 ./deploy.sh up
  SYMBOLS=BTC-USDT,ETH-USDT SEED_SYMBOLS=true ./deploy.sh up
  ./deploy.sh down
EOF
}

parse_args() {
	command="up"
	command_args=()
	local command_seen=false

	while [[ "$#" -gt 0 ]]; do
		case "$1" in
			--version)
				if [[ "$#" -lt 2 || -z "${2:-}" ]]; then
					printf '%s\n' '--version requires a value' >&2
					exit 2
				fi
				VERSION="$2"
				shift 2
				;;
			--version=*)
				VERSION="${1#--version=}"
				if [[ -z "${VERSION}" ]]; then
					printf '%s\n' '--version requires a value' >&2
					exit 2
				fi
				shift
				;;
			--build)
				BUILD_IMAGE=true
				shift
				;;
			--no-build)
				BUILD_IMAGE=false
				shift
				;;
			up|down|restart|ps|logs|build|config|render|help|-h|--help)
				if [[ "${command_seen}" == "true" ]]; then
					command_args+=("$1")
				else
					command="$1"
					command_seen=true
				fi
				shift
				;;
			*)
				if [[ "${command_seen}" == "true" ]]; then
					command_args+=("$1")
					shift
					continue
				fi
				printf 'unknown command or option: %s\n' "$1" >&2
				usage >&2
				exit 2
				;;
		esac
	done
}

validate_image_version() {
	if [[ ! "${VERSION}" =~ ^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$ ]]; then
		printf 'invalid VERSION %q: expected a Docker tag using letters, numbers, underscore, dot or dash\n' "${VERSION}" >&2
		exit 1
	fi
}

resolve_quick_match_image() {
	validate_image_version
	if [[ -z "${QUICK_MATCH_IMAGE}" ]]; then
		QUICK_MATCH_IMAGE="${IMAGE_NAME}:${VERSION}"
	fi
	export QUICK_MATCH_IMAGE
}

build_image_enabled() {
	case "${BUILD_IMAGE}" in
		true|TRUE|1|yes|YES|y|Y)
			return 0
			;;
		false|FALSE|0|no|NO|n|N)
			return 1
			;;
		*)
			printf 'invalid BUILD_IMAGE %q: expected true or false\n' "${BUILD_IMAGE}" >&2
			exit 1
			;;
	esac
}

compose_up() {
	local args=(up -d)
	if build_image_enabled; then
		args+=(--build)
	else
		args+=(--no-build)
	fi
	args+=("$@")
	compose "${args[@]}"
}

compose_base() {
	if docker compose version >/dev/null 2>&1; then
		docker compose -f "${BASE_COMPOSE_FILE}" "$@"
		return
	fi
	if command -v docker-compose >/dev/null 2>&1; then
		docker-compose -f "${BASE_COMPOSE_FILE}" "$@"
		return
	fi
	printf 'docker compose or docker-compose is required\n' >&2
	exit 1
}

compose() {
	if docker compose version >/dev/null 2>&1; then
		docker compose -f "${BASE_COMPOSE_FILE}" -f "${GENERATED_COMPOSE_FILE}" "$@"
		return
	fi
	if command -v docker-compose >/dev/null 2>&1; then
		docker-compose -f "${BASE_COMPOSE_FILE}" -f "${GENERATED_COMPOSE_FILE}" "$@"
		return
	fi
	printf 'docker compose or docker-compose is required\n' >&2
	exit 1
}

trim() {
	local value="$1"
	value="${value#"${value%%[![:space:]]*}"}"
	value="${value%"${value##*[![:space:]]}"}"
	printf '%s' "${value}"
}

service_name_for_symbol() {
	local symbol="$1"
	local lowered
	lowered="$(printf '%s' "${symbol}" | tr '[:upper:]' '[:lower:]')"
	printf '%s' "${lowered}" | sed 's/[^a-z0-9]/_/g'
}

validate_symbol() {
	local symbol="$1"
	if [[ ! "${symbol}" =~ ^[A-Za-z0-9._-]+$ ]]; then
		printf 'invalid symbol %q: only letters, numbers, dot, underscore and dash are supported\n' "${symbol}" >&2
		exit 1
	fi
}

validate_symbol_status() {
	local status="$1"
	if [[ ! "${status}" =~ ^[A-Za-z0-9_]+$ ]]; then
		printf 'invalid symbol status %q: only letters, numbers and underscore are supported\n' "${status}" >&2
		exit 1
	fi
}

yaml_quote() {
	local value="$1"
	value="$(printf '%s' "${value}" | sed "s/'/''/g")"
	printf "'%s'" "${value}"
}

sql_quote() {
	local value="$1"
	value="$(printf '%s' "${value}" | sed "s/'/''/g")"
	printf "'%s'" "${value}"
}

seed_symbols_enabled() {
	case "${SEED_SYMBOLS}" in
		true|TRUE|1|yes|YES|y|Y)
			return 0
			;;
		false|FALSE|0|no|NO|n|N)
			return 1
			;;
		*)
			printf 'invalid SEED_SYMBOLS %q: expected true or false\n' "${SEED_SYMBOLS}" >&2
			exit 1
			;;
	esac
}

status_filter_sql() {
	local raw status
	local statuses=()
	if [[ -z "${SYMBOL_STATUS_FILTER}" || "${SYMBOL_STATUS_FILTER}" == "all" || "${SYMBOL_STATUS_FILTER}" == "ALL" ]]; then
		printf ''
		return
	fi
	IFS=',' read -r -a statuses <<< "${SYMBOL_STATUS_FILTER}"
	local quoted=()
	for raw in "${statuses[@]}"; do
		status="$(trim "${raw}")"
		if [[ -z "${status}" ]]; then
			continue
		fi
		validate_symbol_status "${status}"
		quoted+=("$(sql_quote "${status}")")
	done
	if [[ "${#quoted[@]}" -eq 0 ]]; then
		printf ''
		return
	fi
	local joined
	joined="$(IFS=,; printf '%s' "${quoted[*]}")"
	printf ' WHERE status IN (%s)' "${joined}"
}

wait_for_postgres() {
	local attempt
	for attempt in $(seq 1 60); do
		if compose_base exec -T postgres pg_isready -U "${POSTGRES_USER}" -d "${POSTGRES_DB}" >/dev/null 2>&1; then
			return
		fi
		sleep 1
	done
	printf 'postgres did not become ready in time\n' >&2
	exit 1
}

prepare_database_for_symbol_query() {
	if [[ -n "${SYMBOLS}" ]]; then
		return
	fi
	if [[ "${DB_DRIVER}" != "postgres" ]]; then
		printf 'database symbol discovery requires DB_DRIVER=postgres; set SYMBOLS=... to override\n' >&2
		exit 1
	fi
	compose_base up -d postgres redis kafka
	wait_for_postgres
	if build_image_enabled; then
		compose_base build migrate
		compose_base run --rm migrate
	else
		compose_base run --rm --no-build migrate
	fi
}

query_database_symbols() {
	local sql output
	sql="SELECT code FROM symbols$(status_filter_sql) ORDER BY code;"
	if ! output="$(compose_base exec -T -e PGPASSWORD="${POSTGRES_PASSWORD}" postgres psql "${DB_DSN}" -Atc "${sql}")"; then
		printf 'failed to query symbols from database; set SYMBOLS=... to override\n' >&2
		exit 1
	fi
	printf '%s\n' "${output}" | awk 'NF {print}' | paste -sd, -
}

resolve_symbols() {
	if [[ -n "${SYMBOLS}" ]]; then
		return
	fi
	SYMBOLS="$(query_database_symbols)"
	if [[ -z "${SYMBOLS}" ]]; then
		printf 'no symbols found in database for SYMBOL_STATUS_FILTER=%q\n' "${SYMBOL_STATUS_FILTER}" >&2
		printf 'insert rows into symbols or set SYMBOLS=... as an explicit local override\n' >&2
		exit 1
	fi
}

validate_positive_int() {
	local name="$1"
	local value="$2"
	if [[ ! "${value}" =~ ^[0-9]+$ ]] || [[ "${value}" -le 0 ]]; then
		printf '%s must be a positive integer, got %q\n' "${name}" "${value}" >&2
		exit 1
	fi
}

validate_non_negative_int() {
	local name="$1"
	local value="$2"
	if [[ ! "${value}" =~ ^[0-9]+$ ]]; then
		printf '%s must be a non-negative integer, got %q\n' "${name}" "${value}" >&2
		exit 1
	fi
}

asset_pair_for_symbol() {
	local symbol="$1"
	local base quote
	if [[ "${symbol}" == *-* ]]; then
		base="${symbol%-*}"
		quote="${symbol##*-}"
	elif [[ "${symbol}" == *_* ]]; then
		base="${symbol%_*}"
		quote="${symbol##*_}"
	elif [[ "${symbol}" == *.* ]]; then
		base="${symbol%.*}"
		quote="${symbol##*.}"
	else
		base="${symbol}"
		quote="${DEFAULT_QUOTE_ASSET}"
	fi
	if [[ -z "${base}" || -z "${quote}" ]]; then
		printf 'cannot infer base/quote assets from symbol %q\n' "${symbol}" >&2
		exit 1
	fi
	printf '%s %s' "${base}" "${quote}"
}

prepare_symbol_seed_sql() {
	validate_non_negative_int SYMBOL_PRICE_SCALE "${SYMBOL_PRICE_SCALE}"
	validate_non_negative_int SYMBOL_QTY_SCALE "${SYMBOL_QTY_SCALE}"
	validate_positive_int SYMBOL_TICK_SIZE "${SYMBOL_TICK_SIZE}"
	validate_positive_int SYMBOL_LOT_SIZE "${SYMBOL_LOT_SIZE}"
	{
		printf -- '-- Generated by deploy.sh. Do not edit directly.\n'
		printf 'CREATE TABLE IF NOT EXISTS symbols (\n'
		printf '  id bigserial PRIMARY KEY,\n'
		printf '  code varchar(32) NOT NULL UNIQUE,\n'
		printf '  base_asset varchar(32) NOT NULL,\n'
		printf '  quote_asset varchar(32) NOT NULL,\n'
		printf '  price_scale integer NOT NULL,\n'
		printf '  qty_scale integer NOT NULL,\n'
		printf '  tick_size bigint NOT NULL,\n'
		printf '  lot_size bigint NOT NULL,\n'
		printf '  price_limit_low bigint NOT NULL DEFAULT 0,\n'
		printf '  price_limit_high bigint NOT NULL DEFAULT 0,\n'
		printf '  min_notional bigint NOT NULL DEFAULT 0,\n'
		printf '  max_notional bigint NOT NULL DEFAULT 0,\n'
		printf '  min_order_qty bigint NOT NULL DEFAULT 0,\n'
		printf '  max_order_qty bigint NOT NULL DEFAULT 0,\n'
		printf '  status varchar(16) NOT NULL,\n'
		printf '  created_at timestamptz NOT NULL,\n'
		printf '  updated_at timestamptz NOT NULL\n'
		printf ');\n'
	} > "${GENERATED_SYMBOL_SQL_FILE}"
}

append_symbol_seed_sql() {
	local symbol="$1"
	local base quote
	read -r base quote <<< "$(asset_pair_for_symbol "${symbol}")"
	cat >> "${GENERATED_SYMBOL_SQL_FILE}" <<EOF
INSERT INTO symbols (code, base_asset, quote_asset, price_scale, qty_scale, tick_size, lot_size, status, created_at, updated_at)
VALUES ($(sql_quote "${symbol}"), $(sql_quote "${base}"), $(sql_quote "${quote}"), ${SYMBOL_PRICE_SCALE}, ${SYMBOL_QTY_SCALE}, ${SYMBOL_TICK_SIZE}, ${SYMBOL_LOT_SIZE}, $(sql_quote "${SYMBOL_STATUS}"), NOW(), NOW())
ON CONFLICT (code) DO NOTHING;
EOF
}

append_symbol_seed_service() {
	local q_sql_volume
	q_sql_volume="$(yaml_quote "${GENERATED_SYMBOL_SQL_FILE}:/seed/symbols.sql:ro")"
	cat >> "${GENERATED_COMPOSE_FILE}" <<EOF
  symbol_seed:
    image: postgres:16
    restart: "no"
    depends_on:
      migrate:
        condition: service_completed_successfully
      postgres:
        condition: service_healthy
    environment:
      POSTGRES_USER: \${POSTGRES_USER:-quick_match}
      POSTGRES_DB: \${POSTGRES_DB:-quick_match}
      PGPASSWORD: \${POSTGRES_PASSWORD:-quick_match}
    volumes:
      - ${q_sql_volume}
    command:
      - psql
      - -v
      - ON_ERROR_STOP=1
      - -h
      - postgres
      - -U
      - \${POSTGRES_USER:-quick_match}
      - -d
      - \${POSTGRES_DB:-quick_match}
      - -f
      - /seed/symbols.sql

EOF
}

generate_symbol_compose() {
	mkdir -p "${GENERATED_DIR}"
	resolve_symbols
	local symbols=()
	local raw symbol
	IFS=',' read -r -a symbols <<< "${SYMBOLS}"

	{
		printf '# Generated by deploy.sh. Do not edit directly.\n'
		printf 'services:\n'
	} > "${GENERATED_COMPOSE_FILE}"
	if seed_symbols_enabled; then
		prepare_symbol_seed_sql
	fi

	local index=0
	for raw in "${symbols[@]}"; do
		symbol="$(trim "${raw}")"
		if [[ -z "${symbol}" ]]; then
			continue
		fi
		validate_symbol "${symbol}"

		local service_symbol
		local node_id
		local q_db_driver q_db_dsn q_image q_kafka_brokers q_log_level q_node_id q_symbol migrate_dependency seed_dependency
		service_symbol="$(service_name_for_symbol "${symbol}")"
		node_id=$((MATCH_NODE_ID_START + index))
		q_db_driver="$(yaml_quote "${DB_DRIVER}")"
		q_db_dsn="$(yaml_quote "${DB_DSN}")"
		q_image="$(yaml_quote "${QUICK_MATCH_IMAGE}")"
		q_kafka_brokers="$(yaml_quote "${KAFKA_BROKERS}")"
		q_log_level="$(yaml_quote "${LOG_LEVEL}")"
		q_node_id="$(yaml_quote "${node_id}")"
		q_symbol="$(yaml_quote "${symbol}")"
		migrate_dependency=$'      migrate:\n        condition: service_completed_successfully\n'
		seed_dependency=""
		if seed_symbols_enabled; then
			append_symbol_seed_sql "${symbol}"
			seed_dependency=$'      symbol_seed:\n        condition: service_completed_successfully\n'
		fi

		cat >> "${GENERATED_COMPOSE_FILE}" <<EOF
  match_${service_symbol}:
    image: ${q_image}
    build:
      context: .
      dockerfile: Dockerfile
    restart: unless-stopped
    depends_on:
${migrate_dependency}${seed_dependency}      postgres:
        condition: service_healthy
      kafka:
        condition: service_healthy
    command:
      - --log-level
      - ${q_log_level}
      - match
      - --symbol
      - ${q_symbol}
      - --kafka-brokers
      - ${q_kafka_brokers}
      - --db-driver
      - ${q_db_driver}
      - --db-dsn
      - ${q_db_dsn}
      - --snowflake-node-id
      - ${q_node_id}

  settle_${service_symbol}:
    image: ${q_image}
    build:
      context: .
      dockerfile: Dockerfile
    restart: unless-stopped
    depends_on:
${migrate_dependency}${seed_dependency}      postgres:
        condition: service_healthy
      kafka:
        condition: service_healthy
    command:
      - --log-level
      - ${q_log_level}
      - settle
      - --symbol
      - ${q_symbol}
      - --kafka-brokers
      - ${q_kafka_brokers}
      - --db-driver
      - ${q_db_driver}
      - --db-dsn
      - ${q_db_dsn}

EOF
		index=$((index + 1))
	done

	if [[ "${index}" -eq 0 ]]; then
		printf 'SYMBOLS must contain at least one symbol\n' >&2
		exit 1
	fi
	if seed_symbols_enabled; then
		append_symbol_seed_service
	fi
}

ensure_generated_compose_file() {
	if [[ -f "${GENERATED_COMPOSE_FILE}" ]]; then
		return
	fi
	mkdir -p "${GENERATED_DIR}"
	{
		printf '# Generated placeholder by deploy.sh.\n'
		printf 'services: {}\n'
	} > "${GENERATED_COMPOSE_FILE}"
}

parse_args "$@"
resolve_quick_match_image

case "${command}" in
	up)
		prepare_database_for_symbol_query
		generate_symbol_compose
		compose_up
		;;
	down)
		ensure_generated_compose_file
		compose down --remove-orphans
		;;
	restart)
		prepare_database_for_symbol_query
		generate_symbol_compose
		compose_up --force-recreate
		;;
	ps)
		ensure_generated_compose_file
		compose ps
		;;
	logs)
		ensure_generated_compose_file
		compose logs -f "${command_args[@]}"
		;;
	build)
		compose_base build
		;;
	config)
		generate_symbol_compose
		compose config
		;;
	render)
		generate_symbol_compose
		printf '%s\n' "${GENERATED_COMPOSE_FILE}"
		;;
	help|-h|--help)
		usage
		;;
	*)
		usage >&2
		exit 2
		;;
esac
