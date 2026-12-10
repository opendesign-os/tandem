#!/bin/sh
installer=https://astral.sh/uv/0.13.10/install.sh

install=
if [ "${1:-}" = install ]; then
    install=1
    shift
fi

find_uv() {
    found=$(command -v uv 2>/dev/null) && [ -x "$found" ] && { printf '%s\n' "$found"; return 0; }
    for folder in "${UV_INSTALL_DIR:-}" "${XDG_BIN_HOME:-}" "$HOME/.local/bin" "$HOME/.cargo/bin" /opt/homebrew/bin /usr/local/bin; do
        [ -n "$folder" ] && [ -x "$folder/uv" ] && { printf '%s\n' "$folder/uv"; return 0; }
    done
    return 1
}

install_uv() {
    [ -n "${CLAUDE_PLUGIN_DATA:-}" ] || return 0
    setup=$CLAUDE_PLUGIN_DATA/setup
    logs=$CLAUDE_PLUGIN_DATA/logs
    mkdir -p "$setup" "$logs" || return 0
    [ -n "$(find "$setup/attempted" -mmin -60 2>/dev/null)" ] && return 0
    [ -n "$(find "$setup/lock" -prune -mmin +10 2>/dev/null)" ] && rmdir "$setup/lock" 2>/dev/null
    mkdir "$setup/lock" 2>/dev/null || return 0
    if ! find_uv >/dev/null; then
        date -u +%Y-%m-%dT%H:%M:%SZ >"$setup/attempted"
        { curl -LsSf "$installer" | sh; } >"$logs/setup.log" 2>&1
    fi
    rmdir "$setup/lock" 2>/dev/null
    return 0
}

uv=$(find_uv)
if [ -z "$uv" ] && [ -n "$install" ]; then
    install_uv
    uv=$(find_uv)
fi
[ -n "$uv" ] || exit 0
PATH=$(dirname "$uv"):$PATH
export PATH
exec "$uv" "$@"
