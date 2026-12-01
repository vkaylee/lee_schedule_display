#!/bin/sh
set -eu
cd "$(dirname "$0")"
exec docker build -f .compose/Dockerfile.prod -t "${APP_IMAGE:-lee-schedule-display:prod}" .
