# App Store Invoice Generator

**Generate pro forma invoices for App Store payouts.**

Turn your monthly App Store Connect CSV into a one-page PDF for your bookkeeping. The CLI groups earnings by region and Apple entity, checks exchange rates and payout totals, and can add a reverse charge note for EU transactions.

Choose English or German. Everything runs locally, with no uploads or API keys.

**[Get started](#get-started)** · [Sample invoice (PDF)](examples/sample-invoice.pdf) · [Sample CSV](examples/report.csv) · [Automation](#automation)

## Get started

### Homebrew on macOS and Linux

```sh
brew install jangocg/tap/appstore-sales-invoices
appstore-sales-invoices --version
```

Homebrew builds the tagged source with Go as a build dependency. Use `brew upgrade jangocg/tap/appstore-sales-invoices` to update.

### Release downloads

Choose your OS and CPU on the [releases page](https://github.com/JangoCG/appstore-sales-invoices/releases/latest). Archives include the CLI, a sample CSV and a fictional configuration. Windows users can extract the ZIP and run `appstore-sales-invoices.exe --help` in PowerShell with the executable on their PATH. macOS downloads are published only after Developer ID signing and Apple notarization. If none are available, use Homebrew.

To install a release archive on Linux or macOS into `~/.local/bin`, run the [installer](scripts/install.sh) from the checkout. It checks SHA-256 before extraction and verifies notarization on macOS.

```sh
bash scripts/install.sh
```

To verify a downloaded archive's GitHub build provenance, run `gh attestation verify <archive> --repo JangoCG/appstore-sales-invoices` for files listed in `checksums.txt`. A separately signed Mac build uses `checksums-macos.txt` and Apple's notarization service.

### Go

Install with Go 1.25 or later. Make sure your Go binary directory is on your `PATH`.

```sh
go install github.com/JangoCG/appstore-sales-invoices@latest
appstore-sales-invoices --help
```

### Try the sample

Clone the repository to build from source and try the fictional report.

```sh
git clone https://github.com/JangoCG/appstore-sales-invoices.git
cd appstore-sales-invoices
go build -trimpath -o bin/appstore-sales-invoices .
bin/appstore-sales-invoices examples/report.csv --config examples/config.json --dry-run --json
bin/appstore-sales-invoices examples/report.csv --config examples/config.json --output-dir out/en
bin/appstore-sales-invoices examples/report.csv --config examples/config.json --lang de --output-dir out/de
```

The dry run validates the sample without writing a file. The last two commands generate [English](examples/sample-invoice.pdf) and [German](examples/sample-invoice-de.pdf) copies of the same invoice.

## Match a payout to your bank statement

In the [fictional example](examples/report.csv), Apple sent **€58 on May 2** for sales in March. Here’s how the two rows in the report add up.

| App Store region | Earnings | Exchange rate | Payout |
| --- | ---: | ---: | ---: |
| Euro-Zone | €40.00 | — | €40.00 |
| Americas | $20.00 | 0.90 EUR/USD | €18.00 |
| **Total** | | | **€58.00** |

The CSV contains the amounts and exchange rates. Add the payment date and transaction ID (CCI) from App Store Connect to match the PDF to the bank transfer. Keep the original CSV alongside the PDF as part of your records.

## Configure your own payouts

Copy [config.json](examples/config.json) outside the repository. Replace the fictional values before using a real report.

| Field | What to enter |
| --- | --- |
| `supplier` | Four strings in order — your name or business, street, city and tax ID label. |
| `bank` | The masked account exactly as it appears after `Paid to` in the CSV. |
| `regions` | Map each exact `Country or Region (Currency)` value to a group key shared by `addresses` and the translation file. |
| `addresses` | The name and address of each entity under your agreement. Check the mapping for your account. |
| `payments` | Remove the sample entry to use the flags below. Alternatively, store the date, transaction ID and expected EUR proceeds per group under the reporting month. |
| `reverse_charge_eu` | The example turns this on to show the optional note for the EU group. Remove it unless it applies to you. The CLI makes no tax decisions. |

Use the [payment details in App Store Connect](https://developer.apple.com/help/app-store-connect/getting-paid/view-payments-and-proceeds/) for the payment date and transaction ID (CCI). The payment date is when Apple sent the money. Your bank may post it later.

```sh
appstore-sales-invoices ~/reports/financial_report.csv --config ~/reports/config.json \
  --payment-date 2025-05-02 --transaction-id 100000001 \
  --output-dir ~/reports/invoices --dry-run --json
```

Replace the example date and ID. Check the result against your bank statement, then remove `--dry-run` to write the PDF. Without `--output-dir`, the file goes to `out/PF-ASC-YYYY-MM.pdf`. Use a separate directory for each account and language. The CLI never overwrites a PDF.

Keep reports, private settings, PDFs and JSON output out of source control. Use only fictional data in `examples/`.

## What the CLI checks

The input must be an English **Payments and Financial Reports** CSV in UTF-8, up to 5 MiB, with one completed EUR payout, one to three region groups and source amounts with at most two decimal places. Compare your export with the [sample CSV](examples/report.csv).

- **Payout.** The CLI checks `Total Owed × Exchange Rate` against each row’s `Proceeds`, allowing for rounding in the displayed rate. The sum of `Proceeds` must match the EUR total in the CSV footer.
- **Earnings.** The CLI converts `Earned` to euros at the same rate and rounds to cents. When `Earned` equals `Total Owed`, it uses Apple’s reported proceeds. The PDF shows any difference between total developer earnings and the payout.
- **Payment details.** The masked account must match the CSV. If you configure a payment for that month, the regional amounts must match the report and any date or ID you pass must match the configuration.

JSON amounts always use a decimal point. The CLI runs locally and never contacts Apple, your bank or your bookkeeping software.

## Automation

Scripts and AI agents with shell access can call the CLI directly. Run this from the repository root with the installed command.

```sh
appstore-sales-invoices examples/report.csv --config examples/config.json --dry-run --json
```

1. Check the exit status. On failure, read the diagnostic from stderr and stop. On success, parse the single JSON object on stdout.
2. Check `period`, `transaction` and `eur` against the payout. The sample returns `"2025-03"`, `"100000001"` and `"58.00"`. Treat IDs and decimal amounts as strings.
3. To save the PDF, repeat the command without `--dry-run`. Use the returned `path` only after a successful write with `dry_run` set to `false`. An existing file causes an error.

Keep real reports and JSON results out of shared logs and model prompts. An agent only needs access to the local executable, input files and output directory.

## Translations

Copy `locales/en.json`, translate the text and all twelve month names, and preserve the keys and placeholders. Choose decimal and grouping separators and reorder the date tokens. Test without rebuilding with `--lang ./my-language.json`. To ship a translation, add it as `locales/xx.json`, rebuild, and use `--lang xx`. The built-in Inter subsets cover Windows-1252 characters. Unsupported glyphs and overflowing text are rejected. Adding scripts outside that repertoire requires an extended PDF font implementation. Language selection changes the PDF, help and application messages. System errors and underlying flag diagnostics may use English.

## Development

Run `go test ./...` and `go vet ./...`. The binary embeds Inter Regular, Medium and SemiBold subsets and their metrics. The Inter font files are distributed under the SIL Open Font License in [fonts/OFL.txt](fonts/OFL.txt).

## Before contributing

Keep private data outside this repository. The CLI itself only needs Go to build.
Contributors need Git, Python 3 and Gitleaks 8.30.1 for the checks.

```sh
git config --local core.hooksPath .githooks
./scripts/check-privacy history
```

The pre-commit hook checks the index. The pre-push hook checks the history of each
outgoing ref. Both reject unapproved paths, symlinks, altered example files and
unexpected font binaries. The project extends Gitleaks' built-in rules. Review
changes to the file policy and fixture checksums in `scripts/check-files.py`.
Use a GitHub noreply address for public commits if you want to keep your email private.

Hooks must be enabled in every clone. GitHub Actions repeats the checks after
upload. Automated checks cannot recognize every personal detail. Read the staged
diff and check author metadata before pushing.

## Releases and licensing

See [RELEASING.md](RELEASING.md) for the release process. The CLI is distributed under the [MIT License](LICENSE). See the [third-party notices](THIRD_PARTY_NOTICES.md) and [Inter font license](fonts/OFL.txt) for bundled components.
