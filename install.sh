#!/bin/sh
set -eu

usage() {
    cat <<'EOF'
usage: ./install.sh [options]

Build mcat from this checkout and install the executable.

options:
  -d, --dir DIR       install directory (default: $MCAT_INSTALL_DIR or ~/.local/bin)
  -p, --prefix DIR    install into DIR/bin
      --version VER   override embedded version
      --uninstall     remove mcat from the install directory
  -h, --help          show this help
EOF
}

validate_version() {
    printf '%s\n' "$1" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+([-+][0-9A-Za-z.+-]+)?$'
}

dest_dir=${MCAT_INSTALL_DIR:-"${HOME:?HOME must be set}/.local/bin"}
version=""
uninstall=0

while [ "$#" -gt 0 ]; do
    case "$1" in
        -d|--dir)
            [ "$#" -ge 2 ] || { echo "missing argument for $1" >&2; exit 2; }
            dest_dir=$2
            shift 2
            ;;
        -p|--prefix)
            [ "$#" -ge 2 ] || { echo "missing argument for $1" >&2; exit 2; }
            dest_dir=${2%/}/bin
            shift 2
            ;;
        --version)
            [ "$#" -ge 2 ] || { echo "missing argument for $1" >&2; exit 2; }
            version=$2
            if ! validate_version "$version"; then
                echo "invalid version: $version" >&2
                exit 2
            fi
            shift 2
            ;;
        --uninstall)
            uninstall=1
            shift
            ;;
        -h|--help)
            usage
            exit 0
            ;;
        *)
            echo "unknown option: $1" >&2
            usage >&2
            exit 2
            ;;
    esac
done

dest_dir=${dest_dir%/}
if [ -z "$dest_dir" ]; then
    dest_dir="/"
fi
target="$dest_dir/mcat"

if [ "$uninstall" -eq 1 ]; then
    if [ -e "$target" ]; then
        rm -f "$target"
        printf 'removed %s\n' "$target"
    else
        printf 'mcat is not installed in %s\n' "$dest_dir"
    fi
    exit 0
fi

if ! command -v go >/dev/null 2>&1; then
    echo "go is required to build mcat from source" >&2
    exit 1
fi

root=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
cd "$root"

tmp=$(mktemp -d "${TMPDIR:-/tmp}/mcat-install.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' HUP INT TERM

ldflags="-s -w"
if [ -n "$version" ]; then
    ldflags="$ldflags -X main.version=$version"
fi

CGO_ENABLED=0 go build -mod=readonly -trimpath -buildvcs=false -ldflags "$ldflags" -o "$tmp/mcat" .
install -d "$dest_dir"
install -m 755 "$tmp/mcat" "$target"

installed_version=$("$target" --version)
printf 'installed %s (%s)\n' "$target" "$installed_version"

case ":$PATH:" in
    *":$dest_dir:"*) ;;
    *)
        printf 'note: %s is not in PATH; add it with:\n' "$dest_dir"
        # shellcheck disable=SC2016 # $PATH is for the reader's shell
        printf '  export PATH="%s:$PATH"\n' "$dest_dir"
        ;;
esac
