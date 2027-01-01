#!/bin/bash
# Add notarized macOS archives to a release using the local macOS keychain.
set -euo pipefail

cd "$(git rev-parse --show-toplevel)"
repo=JangoCG/appstore-sales-invoices
name=appstore-sales-invoices
tag=${1:?Usage: scripts/release-macos.sh vX.Y.Z}
[[ $(uname -s) == Darwin && $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || exit 1
: "${NOTARY_PROFILE:?Set NOTARY_PROFILE to your notarytool keychain profile name}"
ids=$(security find-identity -v -p codesigning | awk '/"Developer ID Application:/ {print $2}')
identity=${DEVELOPER_ID:-$ids}
if [[ ! $identity =~ ^[[:xdigit:]]{40}$ ]] || ! grep -Fixq "$identity" <<<"$ids"; then
  echo 'Select one available Developer ID Application identity by setting DEVELOPER_ID to its fingerprint.' >&2
  exit 1
fi
xcrun notarytool history --keychain-profile "$NOTARY_PROFILE" --output-format json >/dev/null
commit=$(gh api "repos/$repo/commits/$tag" --jq .sha)
[[ $(git rev-parse HEAD) == "$commit" ]] || { echo 'Check out the exact published commit first.' >&2; exit 1; }
assets=$(gh release view "$tag" -R "$repo" --json assets --jq '.assets[].name')
if grep -Eq '(_darwin_|^checksums-macos.txt$)' <<<"$assets"; then
  echo 'This release already has macOS assets. No changes made.' >&2
  exit 1
fi

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
git archive "$commit" | tar -xf - -C "$work"
cd "$work"
version=${tag#v}
for arch in arm64 amd64; do
  mkdir "$arch"
  CGO_ENABLED=0 GOOS=darwin GOARCH=$arch go build -trimpath -mod=readonly \
    -ldflags="-s -w -X main.version=$version" -o "$arch/$name" .
  codesign --force --timestamp --options runtime --identifier "com.github.JangoCG.$name" \
    --sign "$identity" "$arch/$name"
  codesign --verify --strict "$arch/$name"
done
/usr/bin/zip -q submission.zip "arm64/$name" "amd64/$name"
xcrun notarytool submit submission.zip --keychain-profile "$NOTARY_PROFILE" \
  --wait --timeout 40m --output-format json > result.json
[[ $(plutil -extract status raw result.json) == Accepted ]] || {
  echo 'Apple did not accept the binaries. Check notarytool history and log.' >&2
  exit 1
}
for arch in arm64 amd64; do
  codesign --verify --strict --check-notarization "$arch/$name"
  COPYFILE_DISABLE=1 tar -czf "${name}_${version}_darwin_${arch}.tar.gz" \
    LICENSE THIRD_PARTY_NOTICES.md README.md fonts/OFL.txt examples/config.json examples/report.csv -C "$arch" "$name"
done
shasum -a 256 ./*_darwin_*.tar.gz > checksums-macos.txt
gh release upload "$tag" -R "$repo" ./*_darwin_*.tar.gz checksums-macos.txt
