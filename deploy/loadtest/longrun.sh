#!/usr/bin/env sh
set -eu

DURATION="${DURATION:-24h}"
echo "starting long-run test for ${DURATION}"
sh deploy/loadtest/run.sh
echo "run reconciliation after long-run and attach report artifacts"
