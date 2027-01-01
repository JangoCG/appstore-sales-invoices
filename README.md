# App Store Sales Invoices

## Why this exists

Your bank statement shows a single €58 payment from Apple in May. Your March App Store report lists €40 in European earnings and $20 in US earnings. How do you show your bookkeeper that these figures match?

In this example, Apple converted $20 to €18 at 0.90 EUR per USD. That explains the €58 deposit. The CSV contains the exchange rate and regional amounts. The payment date and transaction ID come from the payout details in App Store Connect.

This offline CLI checks the figures and puts them together in a one-page pro forma PDF in English or German. Keep it with the original CSV as an internal record of a payment you already received.

**[View the sample invoice (PDF)](examples/sample-invoice.pdf)** · [Source CSV](examples/report.csv) · [Deutsch](#deutsch) · [Translations](#translations)

## Try it

Use Go 1.25 or newer. From the project root run

```sh
go build -trimpath -o bin/appstore-invoice .
bin/appstore-invoice examples/report.csv --config examples/config.json --dry-run --json
bin/appstore-invoice examples/report.csv --config examples/config.json --lang en --output-dir out/en
bin/appstore-invoice examples/report.csv --config examples/config.json --lang de --output-dir out/de
```

All sample data is fictional. Both language versions refer to the same payment. Existing PDFs are never overwritten.

## Use your own data

1. Download an **English** monthly Payments and Financial Reports CSV from App Store Connect after payment. Keep the original in your records. Supported input is UTF-8, up to 5 MiB, with one EUR payout, one to three configured region groups and source amounts with at most two decimal places.
2. Copy the example configuration **outside the checkout**. Set `supplier` to an array of name, street, city and tax label. Set `bank` to the masked value after “Paid to”. Replace the example recipients and mapping with the actual entities for your agreement. Labels in `regions` are exact matches for the CSV column “Country or Region (Currency)”. The values are keys in `addresses` and the translation file.
3. Remove the fictional `payments` entry. Supply payment date and transaction ID from the payout detail screen. Alternatively store them in `payments` under the reporting month with expected EUR proceeds by region. The CLI checks configured values against the CSV and flags. The report month and payment date can differ.
4. Set `reverse_charge_eu` to true only if the EU note applies to you. It is off when omitted and only affects the EU group. This tool does not determine your tax treatment or send invoices. Review the document before using it.

```sh
bin/appstore-invoice ~/reports/financial_report.csv --config ~/reports/config.json \
  --payment-date 2025-05-02 --transaction-id 100000001 --dry-run --json
```

Omit `--dry-run` to write the PDF. The default destination is `out/PF-ASC-YYYY-MM.pdf`. Use a separate output directory per account or language. Keep real exports, configurations, PDFs and JSON output private. Never replace the committed sample files with real data.

## Amounts

The rate is Apple's **Exchange Rate**, in EUR per source currency unit. The CLI checks **Total Owed** times that rate against **Proceeds** with a rounding tolerance for the displayed rate. It checks the sum of proceeds against the payout footer. **Earned** is converted using the same rate and rounded to cents. If Earned equals Total Owed, the reported proceeds take precedence. These are developer earnings, not consumer prices. JSON amounts use a decimal point in either language.

## Translations

Copy `locales/en.json`, translate the text and all twelve month names, and preserve the keys and placeholders. Choose decimal and grouping separators and reorder the date tokens. Test without rebuilding with `--lang ./my-language.json`. To ship a translation, add it as `locales/xx.json`, rebuild, and use `--lang xx`. The built-in Inter subsets cover Windows-1252 characters. Unsupported glyphs and overflowing text are rejected. Adding scripts outside that repertoire requires an extended PDF font implementation. Language selection changes the PDF, help and application messages. System errors and underlying flag diagnostics may use English.

## Deutsch

### Warum gibt es dieses Tool?

Im Mai gehen 58 € von Apple auf deinem Konto ein. Im Märzbericht stehen 40 € für Europa und 20 US-Dollar für die USA. Wie erklärst du deiner Buchhaltung, dass die Beträge zusammenpassen?

Im Beispiel hat Apple die 20 US-Dollar zum Kurs von 0,90 EUR je USD in 18 € umgerechnet. Zusammen mit den 40 € aus Europa ergibt das die Auszahlung von 58 €. Die Beträge und den Wechselkurs liest die CLI aus der englischen CSV. Zahlungsdatum und Transaktionsnummer ergänzt du aus den Auszahlungsdetails in App Store Connect.

Die CLI prüft die Beträge und erstellt lokal einen einseitigen Pro-forma-Beleg auf Deutsch oder Englisch. Bewahre ihn zusammen mit der Original-CSV auf. Die Zahlung ist bereits eingegangen.

**[Beispielbeleg öffnen (PDF, Englisch)](examples/sample-invoice.pdf)** · [Zugehörige CSV](examples/report.csv)

### Ausprobieren

Alle Beispieldaten sind fiktiv. Mit Go ab 1.25 im Projektordner starten.

```sh
go build -trimpath -o bin/appstore-invoice .
bin/appstore-invoice --lang de --help
bin/appstore-invoice examples/report.csv --config examples/config.json --lang de --dry-run --json
bin/appstore-invoice examples/report.csv --config examples/config.json --lang de --output-dir out/de
```

Für eigene Abrechnungen die Beispielkonfiguration außerhalb des Repositories kopieren. Absender, maskiertes Bankkonto, Regionen und Gesellschaften prüfen und ersetzen. Die Beispieldaten unter `payments` entfernen. Zahlungsdatum und Transaktionsnummer aus App Store Connect mit `--payment-date JJJJ-MM-TT` und `--transaction-id NUMMER` angeben. Alternativ die Daten samt regionalen EUR-Beträgen im jeweiligen Monat hinterlegen. Den EU-Hinweis nur bei zutreffender steuerlicher Behandlung aktivieren.

Der Kurs stammt aus der Spalte `Exchange Rate`. Maßgeblich für die Auszahlung ist `Proceeds`. Deutsche und englische Fassungen derselben Auszahlung nur einmal erfassen. Der Generator unterstützt derzeit abgeschlossene Auszahlungen in EUR. Weitere Übersetzungen lassen sich über `--lang ./sprache.json` laden.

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
