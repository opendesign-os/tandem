#!/bin/sh

installer=https://astral.sh/uv/0.13.10/install.sh
install=false
if [ "${1-}" = install ]; then
    install=true
    shift
fi

find_uv() {
    if found=$(command -v uv 2>/dev/null) && [ -x "$found" ]; then
        printf '%s\n' "$found"
        return 0
    fi
    for folder in "${UV_INSTALL_DIR-}" "${XDG_BIN_HOME-}" "$HOME/.local/bin" "$HOME/.cargo/bin" /opt/homebrew/bin /usr/local/bin; do
        if [ -n "$folder" ] && [ -x "$folder/uv" ]; then
            printf '%s\n' "$folder/uv"
            return 0
        fi
    done
    return 1
}

install_uv() {
    [ -n "${CLAUDE_PLUGIN_DATA-}" ] || return 0
    setup="$CLAUDE_PLUGIN_DATA/setup"
    log="$CLAUDE_PLUGIN_DATA/logs/setup.log"
    mkdir -p "$setup" "$CLAUDE_PLUGIN_DATA/logs" || return 0
    if [ -f "$setup/attempted" ] && [ -n "$(find "$setup/attempted" -mmin -60 2>/dev/null)" ]; then
        return 0
    fi
    if [ -d "$setup/lock" ] && [ -n "$(find "$setup/lock" -prune -mmin +10 2>/dev/null)" ]; then
        rmdir "$setup/lock" 2>/dev/null
    fi
    mkdir "$setup/lock" 2>/dev/null || return 0
    if ! find_uv >/dev/null; then
        date >"$setup/attempted"
        if command -v curl >/dev/null 2>&1; then
            curl -LsSf "$installer" 2>"$log" | sh >>"$log" 2>&1
        else
            wget -qO- "$installer" 2>"$log" | sh >>"$log" 2>&1
        fi
    fi
    rmdir "$setup/lock" 2>/dev/null
    return 0
}

uv=$(find_uv)
if [ -z "$uv" ] && [ "$install" = true ]; then
    install_uv
    uv=$(find_uv)
fi
[ -n "$uv" ] || exit 0
PATH="${uv%/*}:$PATH"
export PATH
exec "$uv" "$@"
