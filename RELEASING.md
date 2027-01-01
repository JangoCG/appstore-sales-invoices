# Publishing a release

Use a clean checkout of main. Check the sample documents and run the test suite, `go vet ./...`, `./scripts/check-privacy history`, `goreleaser check` and `goreleaser release --snapshot --skip=publish,sign,notarize`. Snapshots are for local testing only.

Push a stable `vX.Y.Z` tag pointing to a reviewed commit on main. The release workflow repeats the checks, builds with GoReleaser, signs the SHA-256 manifest with Cosign and publishes provenance attestations. Check the workflow and release assets before announcing the release. Never move a published tag.

## Apple distribution

The Homebrew formula builds locally. The separate macOS downloads require Developer ID Application signing and Apple notarization. A developer certificate discloses the signing team's identity. Use an identity approved for public distribution.

### Automated signing

Use the GitHub environment named `release`. Restrict it to trusted release tags and review workflow changes before enabling signing. Configure these environment secrets using GitHub's settings.

| Secret | Value |
| --- | --- |
| `MACOS_SIGN_P12` | Base64-encoded Developer ID Application certificate and private key in PKCS#12 format |
| `MACOS_SIGN_PASSWORD` | Password for the PKCS#12 file |
| `MACOS_NOTARY_KEY` | Base64-encoded App Store Connect API private key |
| `MACOS_NOTARY_KEY_ID` | API key ID |
| `MACOS_NOTARY_ISSUER_ID` | API issuer ID |

With all five values set, GoReleaser waits for Apple before packaging the Mac builds. A partial configuration fails the job. With none configured, the job publishes Linux and Windows archives only. Keep signing material out of Git, logs and chat.

### Signing on a Mac

To keep the private key in the local keychain, use a Mac with one valid Developer ID Application identity, Xcode, Go, an authenticated GitHub CLI and a stored `notarytool` profile. Check out the published tag. Set `DEVELOPER_ID` to the certificate fingerprint if multiple identities are available.

```sh
NOTARY_PROFILE=your-profile scripts/release-macos.sh vX.Y.Z
```

The script verifies the release commit, builds both architectures from the committed source, signs with hardened runtime and a timestamp, submits the ZIP to Apple and checks both tickets before uploading the archives with a separate checksum manifest. It refuses to replace existing macOS assets.
