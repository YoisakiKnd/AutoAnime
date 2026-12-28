#!/usr/bin/env bash
# Build two native third-party fnOS packages. Stage only release files, never a working tree.
set -euo pipefail
cd "$(dirname "$0")/.."
version=${VERSION:-0.0.0-dev}
version=${version#v}
if [[ ! $version =~ ^[0-9]+[.][0-9]+[.][0-9]+(-[a-zA-Z0-9]+([.-][a-zA-Z0-9]+)*)?$ ]]; then
    echo "Invalid VERSION: $version" >&2; exit 1
fi
stage=$(mktemp -d "$PWD/dist/.fnos-XXXXXXXX")
trap 'rm -rf "$stage"' EXIT

# Pin the host tool independently of the NAS architecture. FNPACK can also point
# at a local fnpack with an imported developer certificate for a signed build.
if [[ -n ${FNPACK:-} ]]; then
    fnpack=$(command -v "$FNPACK")
    [[ $fnpack == /* ]] || fnpack="$PWD/$fnpack"
else
    case "$(uname -s)-$(uname -m)" in
        Linux-x86_64) host=linux-amd64; sha=54b97fa7b70968c4d05c79840f5daeff508957d0bb2062fdb0376d00d9615c93 ;;
        Linux-aarch64) host=linux-arm; sha=775b2e15ac8ad8b98bbcc534e7a285b3a09074eb2ffc96aea4ed2a2dccc6ba03 ;;
        Darwin-x86_64) host=darwin-amd64; sha=30a9f50a35e8d8d425b687881761478c3c778e9c0da3a1b59f298b666dd7a268 ;;
        Darwin-arm64) host=darwin-arm64; sha=d40cb00896cb2a5d211357d255750ed0cbe7f2d141df671c2b717afb4e74bf77 ;;
        *) echo "Set FNPACK to an installed fnpack executable" >&2; exit 1 ;;
    esac
    fnpack="$stage/fnpack"
    tool=fnpack-1.2.3-$host
    if ! curl -fsSL --retry 2 --max-time 60 "https://static2.fnnas.com/fnpack/$tool" -o "$fnpack"; then
        [[ $host == linux-amd64 ]] || exit 1
        curl -fsSL --retry 2 --max-time 60 "https://raw.githubusercontent.com/fnnas-apps/fnpack/v1.2.3/archives/$tool" -o "$fnpack"
    fi
    if command -v sha256sum >/dev/null; then check=(sha256sum); else check=(shasum -a 256); fi
    printf '%s  %s\n' "$sha" "$fnpack" | "${check[@]}" -c -
    chmod 755 "$fnpack"
fi

src=deploy/fnos
pack() {
    local arch=$1 platform=$2 pkg="$stage/$1" hook
    mkdir -p "$pkg"/{app/bin,app/ui/images,cmd,config,wizard}
    sed -e "s/@VERSION@/$version/g" -e "s/@PLATFORM@/$platform/g" "$src/manifest" > "$pkg/manifest"
    cp "$src"/config/{privilege,resource} "$pkg/config/"
    cp "$src"/ICON{,_256}.PNG "$pkg/"
    cp "$src/ICON.PNG" "$pkg/app/ui/images/icon_64.png"
    cp "$src/ICON_256.PNG" "$pkg/app/ui/images/icon_256.png"
    cp "$src/app/ui/config" "$pkg/app/ui/"
    cp "$src/wizard/install" "$pkg/wizard/install"
    cp "$src/wizard/install" "$pkg/wizard/config"
    install -m 755 "$src/cmd/main" "$pkg/cmd/main"
    # fnOS owns the persistent directories and wizard values. Never reset them on upgrade.
    for hook in {install,upgrade,uninstall,config}_{init,callback}; do
        printf '#!/bin/bash\nexit 0\n' > "$pkg/cmd/$hook"
        chmod 755 "$pkg/cmd/$hook"
    done
    install -m 755 "dist/autoanime-linux-$arch" "$pkg/app/bin/autoanime"
    (cd "$pkg" && "$fnpack" build)
    mv "$pkg/autoanime.fpk" "$stage/AutoAnime-fnOS-$arch.fpk"
}

pack amd64 x86
pack arm64 arm
mv "$stage"/AutoAnime-fnOS-*.fpk dist/
