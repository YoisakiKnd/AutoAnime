#!/usr/bin/env bash
# Unpack the actual Release assets. On Linux run the matching binary via cmd/main.
set -euo pipefail
cd "$(dirname "$0")/.."
root=$PWD
version=${VERSION:-0.0.0-dev}
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

verify() (
    mkdir -p "$tmp/$1/target"
    cd "$tmp/$1"
    tar -xzf "$root/dist/AutoAnime-fnOS-$1.fpk"
    tar -xzf app.tgz -C target
    cmp target/bin/autoanime "$root/dist/autoanime-linux-$1"
    [[ -x cmd/main && -x target/bin/autoanime ]]
    bash -n cmd/main
    grep -Eq "^platform += $2$" manifest
    [[ $(awk '$1 == "version" { print $3 }' manifest) == "${version#v}" ]]
    local port entry
    port=$(awk '$1 == "service_port" { print $3 }' manifest)
    entry=$(awk '$1 == "desktop_applaunchname" { print $3 }' manifest)
    jq -e --arg id "$entry" --arg port "$port" '.[".url"][$id] | .type == "url" and .port == $port' target/ui/config >/dev/null
    jq -e '.defaults["run-as"] == "package"' config/privilege >/dev/null
    jq -e '.["data-share"].shares[0].name == "AutoAnime"' config/resource >/dev/null
    jq -e '.[0].items | any(.type == "password" and .field == "wizard_password")' wizard/install >/dev/null
    cmp wizard/install wizard/config
    cmp ICON.PNG target/ui/images/icon_64.png
    cmp ICON_256.PNG target/ui/images/icon_256.png
    echo "Verified $1 FPK (platform=$2, entry=$entry, port=$port)"
)
verify amd64 x86
verify arm64 arm

case "$(uname -s)-$(uname -m)" in
    Linux-x86_64) cd "$tmp/amd64" ;;
    Linux-aarch64) cd "$tmp/arm64" ;;
    *) exit 0 ;;
esac
export TRIM_APPDEST="$PWD/target" TRIM_PKGVAR="$PWD/var" TRIM_TEMP_LOGFILE="$PWD/error"
export TRIM_DATA_SHARE_PATHS="$PWD/shared folder/AutoAnime"
TRIM_SERVICE_PORT=$(awk '$1 == "service_port" { print $3 }' manifest)
export TRIM_SERVICE_PORT
mkdir -p "$TRIM_PKGVAR" "$TRIM_DATA_SHARE_PATHS"
trap 'cmd/main stop || :; rm -rf "$tmp"' EXIT
trap 'cat error var/autoanime.log 2>/dev/null || :' ERR
if wizard_password=short cmd/main start; then exit 1; fi
if TRIM_DATA_SHARE_PATHS='' wizard_password=0123456789abcdef cmd/main start; then exit 1; fi
rm -f error
echo $$ > var/autoanime.pid
cmd/main stop  # stale PID must not signal this shell
if cmd/main status; then exit 1; else [[ $? == 3 ]]; fi
wizard_password="$(openssl rand -hex 16)!$;"
export wizard_password
url="http://127.0.0.1:$TRIM_SERVICE_PORT"
export NO_PROXY=127.0.0.1 no_proxy=127.0.0.1
cmd/main start
cmd/main status
pid=$(cat var/autoanime.pid)
cmd/main start
[[ $(cat var/autoanime.pid) == "$pid" ]]
[[ $(curl -sS -o /dev/null -w '%{http_code}' "$url/api/state") == 401 ]]
curl -fsS -u "admin:$wizard_password" "$url/api/state" | jq -e '.tasks == [] and .subscriptions == []' >/dev/null
curl -fsS -u "admin:$wizard_password" "$url/app.wasm" -o app.wasm
[[ -s app.wasm && -s var/data/autoanime.db && -d $TRIM_DATA_SHARE_PATHS/downloads ]]
cmd/main stop
if cmd/main status; then exit 1; else [[ $? == 3 ]]; fi
db=$(stat -c %i var/data/autoanime.db)
wizard_password="new-$wizard_password" cmd/main start
[[ $(stat -c %i var/data/autoanime.db) == "$db" ]]
[[ $(curl -sS -u "admin:$wizard_password" -o /dev/null -w '%{http_code}' "$url/api/state") == 401 ]]
curl -fsS -u "admin:new-$wizard_password" "$url/api/state" -o /dev/null
cmd/main stop
if grep -qF "$wizard_password" var/autoanime.log; then exit 1; fi
echo "Verified $(uname -m) startup, protected API, embedded Web client, restart and shutdown"
