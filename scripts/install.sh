#!/bin/sh
set -eu

fail() { echo "meaw: $*" >&2; exit 1; }

install_meaw() {
    base=${MEAW_RELEASE_URL:-https://github.com/MAXxDEVIL/meaw-ai/releases/latest/download}
    case "$(uname -s)" in
        Linux) os=linux ;;
        Darwin) os=darwin ;;
        *) fail "Expected Linux or macOS." ;;
    esac
    case "$(uname -m)" in
        x86_64|amd64) arch=amd64 ;;
        arm64|aarch64) arch=arm64 ;;
        *) fail "Expected x86-64 or ARM64." ;;
    esac

    tmp=$(mktemp -d)
    trap 'rm -rf "$tmp"' EXIT
    trap 'exit 1' HUP INT TERM
    curl -fsSL "$base/checksums.txt" -o "$tmp/checksums.txt" ||
        fail "Cannot download checksums. Check connectivity and whether a release is published."
    entry=$(awk -v archive="^meaw_[0-9][0-9A-Za-z.-]*_${os}_${arch}[.]tar[.]gz$" '
        NF == 2 && length($1) == 64 && $1 ~ /^[0-9a-f]+$/ &&
        $2 ~ archive {
            print $1, $2; count++
        }
        END { if (count != 1) exit 1 }
    ' "$tmp/checksums.txt") || fail "Expected one checksum for $os/$arch."
    archive=${entry#* }
    curl -fsSL "$base/$archive" -o "$tmp/archive.tar.gz"
    if command -v sha256sum >/dev/null; then
        digest=$(sha256sum < "$tmp/archive.tar.gz")
    else
        digest=$(shasum -a 256 < "$tmp/archive.tar.gz")
    fi
    [ "${digest%% *}" = "${entry%% *}" ] || fail "SHA-256 mismatch for $archive."

    tar -xzf "$tmp/archive.tar.gz" -C "$tmp" meaw
    bin="$HOME/.local/bin"
    mkdir -p "$bin"
    install -m 755 "$tmp/meaw" "$bin/meaw"
    "$bin/meaw" --version
    echo "Installed $bin/meaw"
    case ":$PATH:" in
        *":$bin:"*) ;;
        *) echo 'Add to your shell profile: export PATH="$HOME/.local/bin:$PATH"' ;;
    esac
}

install_meaw
