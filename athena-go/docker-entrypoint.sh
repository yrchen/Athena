#!/bin/sh
set -eu
umask 077

database=/data/athena.sqlite
host_key=/data/ssh_host_ed25519_key

if [ "$#" -eq 0 ]; then
    set -- serve
fi

if [ "$1" != serve ]; then
    exec /usr/local/bin/athena -db "$database" "$@"
fi
shift

set -- -db "$database" \
    -listen 0.0.0.0:2323 \
    -ssh-listen 0.0.0.0:2222 -ssh-key "$host_key" \
    -web-listen 0.0.0.0:8080 "$@"

case "${ATHENA_DEMO:-0}" in
    0) ;;
    1) set -- -demo "$@" ;;
    *) printf '%s\n' 'ATHENA_DEMO 必須是 0 或 1' >&2; exit 1 ;;
esac

case "${ATHENA_WEB_LOCAL_HTTP:-0}" in
    0) ;;
    1) set -- -web-local-http "$@" ;;
    *) printf '%s\n' 'ATHENA_WEB_LOCAL_HTTP 必須是 0 或 1' >&2; exit 1 ;;
esac

if [ ! -e "$host_key" ]; then
    ssh-keygen -q -t ed25519 -N '' -f "$host_key"
fi

exec /usr/local/bin/athena "$@"
