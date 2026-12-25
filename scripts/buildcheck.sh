#!/bin/sh
# Select an installed toolchain before Go reads go.mod. Never download one.
set -eu
cd "$(dirname "$0")/.."
export GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off
need=$(awk '$1=="go"{print $2;exit}' go.mod)
cache=${GOMODCACHE:-${GOPATH:-$HOME/go}/pkg/mod}
unset GOROOT

compatible() {
    awk -v v="$1" -v n="$need" 'BEGIN {
        if (v !~ /^go[0-9]+\.[0-9]+(\.[0-9]+)?$/) exit 1
        split(substr(v,3), a, "[.]")
        split(n, b, "[.]")
        for (i=1; i<=3; i++)
            if (a[i]+0 != b[i]+0) exit (a[i]+0 < b[i]+0)
    }'
}

# Also look beyond the first go in PATH when it is too old.
oldIFS=$IFS
IFS=:
set -f
for dir in $PATH; do
    IFS=$oldIFS
    [ -n "$dir" ] && [ -x "$dir/go" ] || continue
    version=$("$dir/go" env GOVERSION 2>/dev/null) || continue
    if compatible "$version"; then
        export PATH="$dir:$PATH"
        exec "$dir/go" run ./scripts/go/buildcheck "$@"
    fi
done
set +f
IFS=$oldIFS
for goexe in "$HOME"/.local/go*/bin/go "$HOME"/sdk/go*/bin/go \
    /usr/local/go/bin/go /opt/homebrew/opt/go*/bin/go \
    "$cache"/golang.org/toolchain@*/bin/go; do
    [ -x "$goexe" ] || continue
    version=$("$goexe" env GOVERSION 2>/dev/null) || continue
    if compatible "$version"; then
        export PATH="$(dirname "$goexe"):$PATH"
        exec "$goexe" run ./scripts/go/buildcheck "$@"
    fi
done
echo "Offline build requires Go $need or newer. Install under ~/sdk/go$need or add it to PATH." >&2
exit 1
