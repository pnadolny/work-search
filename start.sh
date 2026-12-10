#!/bin/sh
cd "$(dirname "$0")" || exit 1
exec go run ./cmd/worksearch -addr 0.0.0.0:8081 -db data/worksearch.db
