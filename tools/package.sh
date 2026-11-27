#!/bin/sh
set -eu

if [ "$#" -gt 1 ]; then
    echo 'usage: tools/package.sh [version]' >&2
    exit 2
fi

root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"
out="$root/dist"
mkdir -p "$out"
stage=$(mktemp -d "$out/.mcat-stage.XXXXXX")
trap 'rm -rf "$stage"' EXIT
trap 'exit 1' HUP INT TERM

os=$(go env GOHOSTOS)
arch=$(go env GOHOSTARCH)
case "$os" in
    linux|darwin) ;;
    *) echo "local packaging is supported on Linux and macOS" >&2; exit 2 ;;
esac

validate_version() {
    printf '%s\n' "$1" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+([-+][0-9A-Za-z.+-]+)?$'
}

ldflags="-s -w"
if [ "$#" -eq 1 ]; then
    if ! validate_version "$1"; then
        echo "invalid version: $1" >&2
        exit 2
    fi
    ldflags="$ldflags -X main.version=$1"
fi

CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -mod=readonly -trimpath -buildvcs=false -ldflags "$ldflags" -o "$stage/mcat" .
version=$("$stage/mcat" --version)
version=${version#mcat }
if ! validate_version "$version"; then
    echo "unexpected binary version: $version" >&2
    exit 1
fi

cat > "$stage/INSTALL.md" <<'EOF'
# Run mcat

Extract this archive and run `./mcat README.md` in your terminal.
No Go installation is needed. Copy `mcat` to a directory on your PATH
to run it from anywhere. Use `mcat --help` for commands.
EOF

archive="mcat-$version-$os-$arch.tar.gz"
(
    cd "$stage"
    tar -czf "$archive" mcat INSTALL.md
    case "$os" in
        linux) sha256sum "$archive" ;;
        darwin) shasum -a 256 "$archive" ;;
    esac > "$archive.sha256"
)
mv -f "$stage/$archive" "$stage/$archive.sha256" "$out/"
printf '%s\n' "$out/$archive"
