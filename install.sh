#!/bin/sh
set -eu

repo="bon5co/skillmarket-cli"
version="${SKILLMARKET_VERSION:-latest}"
install_dir="${SKILLMARKET_INSTALL_DIR:-$HOME/.local/bin}"

case "$(uname -s)" in
  Linux) os=linux ;;
  Darwin) os=darwin ;;
  *) echo "skillmarket: unsupported operating system" >&2; exit 1 ;;
esac
case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) echo "skillmarket: unsupported architecture" >&2; exit 1 ;;
esac

if [ "$version" = latest ]; then
  base="https://github.com/$repo/releases/latest/download"
else
  base="https://github.com/$repo/releases/download/$version"
fi
asset="skillmarket_${os}_${arch}"
work_dir="$(mktemp -d)"
trap 'rm -rf "$work_dir"' EXIT INT TERM

curl -fsSL "$base/$asset" -o "$work_dir/$asset"
curl -fsSL "$base/checksums.txt" -o "$work_dir/checksums.txt"
expected="$(awk -v name="$asset" '$2 == name {print $1}' "$work_dir/checksums.txt")"
[ -n "$expected" ] || { echo "skillmarket: checksum missing for $asset" >&2; exit 1; }
if command -v sha256sum >/dev/null 2>&1; then
  actual="$(sha256sum "$work_dir/$asset" | awk '{print $1}')"
else
  actual="$(shasum -a 256 "$work_dir/$asset" | awk '{print $1}')"
fi
[ "$actual" = "$expected" ] || { echo "skillmarket: checksum verification failed" >&2; exit 1; }

mkdir -p "$install_dir"
install -m 0755 "$work_dir/$asset" "$install_dir/skillmarket"
echo "Installed skillmarket to $install_dir/skillmarket"
