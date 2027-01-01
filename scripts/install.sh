#!/bin/bash
set -euo pipefail

name=appstore-sales-invoices
repo=JangoCG/$name
base=https://github.com/$repo/releases
dest=${INSTALL_DIR:-"$HOME/.local/bin"}
case $(uname -s) in
  Darwin) os=darwin ;;
  Linux) os=linux ;;
  *) echo 'Use a Windows ZIP from GitHub Releases.' >&2; exit 1 ;;
esac
case $(uname -m) in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) echo 'Unsupported CPU architecture.' >&2; exit 1 ;;
esac

tag=${VERSION:-}
if [[ -z "$tag" ]]; then
  latest=$(curl -fsSL -o /dev/null -w '%{url_effective}' "$base/latest")
  tag=${latest##*/}
fi
[[ $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo 'Expected a vX.Y.Z release.' >&2; exit 1; }
file=${name}_${tag#v}_${os}_${arch}.tar.gz
url=$base/download/$tag
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
curl -fsSL "$url/checksums.txt" -o "$tmp/sums"
lookup() { awk -v file="$file" '$2 == file || $2 == "./"file {print $1}' "$tmp/sums"; }
expected=$(lookup)
if [[ $os == darwin && -z $expected ]]; then
  if ! curl -fsSL "$url/checksums-macos.txt" -o "$tmp/sums"; then
    echo 'No macOS archive available. Run brew install jangocg/tap/appstore-sales-invoices.' >&2
    exit 1
  fi
  expected=$(lookup)
fi
[[ $expected =~ ^[[:xdigit:]]{64}$ ]] || { echo 'Missing or ambiguous checksum.' >&2; exit 1; }
curl -fsSL "$url/$file" -o "$tmp/$file"
if command -v sha256sum >/dev/null; then
  actual=$(sha256sum "$tmp/$file")
else
  actual=$(shasum -a 256 "$tmp/$file")
fi
[[ ${actual%% *} == "$expected" ]] || { echo 'Checksum mismatch.' >&2; exit 1; }
tar -xzf "$tmp/$file" -C "$tmp" "$name"
[[ -f $tmp/$name && ! -L $tmp/$name ]] || exit 1
if [[ $os == darwin ]]; then
  codesign --verify --strict --check-notarization "$tmp/$name"
fi
mkdir -p "$dest"
install -m 755 "$tmp/$name" "$dest/$name"
printf 'Installed %s in %s\n' "$tag" "$dest"
