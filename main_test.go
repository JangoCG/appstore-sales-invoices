package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/text/encoding/charmap"
)

func example(t *testing.T) (config, string, locale) {
	t.Helper()
	l, e := loadLocale("en")
	if e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile("examples/config.json")
	if e != nil {
		t.Fatal(e)
	}
	var c config
	if e = json.Unmarshal(b, &c); e != nil {
		t.Fatal(e)
	}
	b, e = os.ReadFile("examples/report.csv")
	if e != nil {
		t.Fatal(e)
	}
	return c, string(b), l
}

func hasText(data []byte, text string) bool {
	encoded, err := charmap.Windows1252.NewEncoder().String(text)
	return err == nil && bytes.Contains(data, []byte(fmt.Sprintf("%x", encoded)))
}

func TestVersion(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"--version"}, &out); err != nil || !strings.HasSuffix(out.String(), "version "+cliVersion()+"\n") {
		t.Fatalf("version without a report: %q, %v", out.String(), err)
	}
}

func TestLanguages(t *testing.T) {
	for _, test := range []struct{ lang, title, month, amount, date string }{
		{"en", "Pro forma invoice", "March 2025", "58.00 EUR", "2025-05-02"},
		{"de", "Pro-forma-Rechnung", "März 2025", "58,00 EUR", "02.05.2025"},
		{"locales/de.json", "Pro-forma-Rechnung", "März 2025", "58,00 EUR", "02.05.2025"},
	} {
		t.Run(test.lang, func(t *testing.T) {
			dir := t.TempDir()
			args := []string{"examples/report.csv", "--config", "examples/config.json", "--lang", test.lang, "--output-dir", dir, "--json"}
			var out bytes.Buffer
			if err := run(append(args, "--dry-run"), &out); err != nil {
				t.Fatal(err)
			}
			var result struct {
				Path, EUR, Period, Transaction string
				Dry                            bool `json:"dry_run"`
			}
			if json.Unmarshal(out.Bytes(), &result) != nil || result.EUR != "58.00" || result.Period != "2025-03" || result.Transaction != "100000001" || !result.Dry {
				t.Fatal(out.String())
			}
			if _, err := os.Stat(result.Path); !os.IsNotExist(err) {
				t.Fatal("dry run wrote a file")
			}
			if err := run(args, &out); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(result.Path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.HasPrefix(data, []byte("%PDF-1.4")) || bytes.Count(data, []byte("/FontFile2 ")) != 3 || !bytes.Contains(data, []byte("/Count 1")) {
				t.Fatal("bad PDF")
			}
			for _, s := range []string{test.title, test.month, test.amount, test.date, "Reverse Charge"} {
				if s == "Reverse Charge" && test.lang == "en" {
					s = "reverse charge"
				}

				if !hasText(data, s) {
					t.Error("missing", s)
				}
			}
			if err := run(args, &out); err == nil {
				t.Error("overwrote a file")
			}
		})
	}
}

func TestPayoutWithAdjustment(t *testing.T) {
	c, src, _ := example(t)
	c.Payments = nil
	src = strings.Replace(src, `"20.00","0.90000","18.00"`, `"19.00","0.90000","17.10"`, 1)
	src = strings.Replace(src, "58.00 EUR", "57.10 EUR", 1)
	for _, tc := range []struct{ lang, earned, difference, paid string }{
		{"en", "58.00 EUR", "-0.90 EUR", "57.10 EUR"},
		{"de", "58,00 EUR", "-0,90 EUR", "57,10 EUR"},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			l, err := loadLocale(tc.lang)
			if err != nil {
				t.Fatal(err)
			}
			r, err := readReport(strings.NewReader(src), c, l, "2025-05-02", "100000001")
			if err != nil {
				t.Fatal(err)
			}
			data, err := render(r, c, l)
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range []string{tc.earned, tc.difference, tc.paid, r.Transaction, l.Labels["note"]} {
				if !hasText(data, s) {
					t.Errorf("missing %q", s)
				}
			}
		})
	}
}

func TestInvalidReports(t *testing.T) {
	c, src, l := example(t)
	for _, change := range [][2]string{{"58.00 EUR", "57.99 EUR"}, {"0.90000", "0.85000"}, {"0.90000", "0"}, {"Paid to", "Pending"}, {"****0000", "OTHER"}, {"Americas (USD)", "Unknown (USD)"}, {"Americas (USD)", "Euro-Zone (EUR)"}, {"40.00", "NaN"}, {"Exchange Rate", "FX"}, {"March", "Invalid"}} {
		if _, e := readReport(strings.NewReader(strings.Replace(src, change[0], change[1], 1)), c, l, "", ""); e == nil {
			t.Errorf("accepted %v", change)
		}
	}
	for _, args := range [][2]string{{"2025-01-01", ""}, {"", "1234"}, {"2025-05-03", ""}} {
		if _, e := readReport(strings.NewReader(src), c, l, args[0], args[1]); e == nil {
			t.Error(args)
		}
	}
}

func TestConversions(t *testing.T) {
	for _, tc := range []struct {
		earned, owed, payout cents
		rate                 string
		want                 cents
		valid                bool
	}{
		{2000, 2000, 1800, "0.90000", 1800, true},
		{2000, 1800, 1620, "0.90000", 1800, true},
		{101, 100, 50, "0.50000", 51, true},
		{-101, -100, -50, "0.50000", -51, true},
		{100, 100, 99, "1.00000", 0, false},
	} {
		got, ok := convert(tc.earned, tc.owed, tc.payout, tc.rate, "USD")
		if ok != tc.valid || got != tc.want {
			t.Error(tc, got, ok)
		}
	}
}

func TestCustomLocale(t *testing.T) {
	if _, err := loadLocale("unknown"); err == nil {
		t.Fatal("unsupported language accepted")
	}
	path := filepath.Join(t.TempDir(), "custom.json")
	raw, _ := assets.ReadFile("locales/en.json")
	if err := os.WriteFile(path, bytes.ReplaceAll(raw, []byte("Pro forma invoice"), []byte("Fattura pro forma")), 0600); err != nil {
		t.Fatal(err)
	}
	l, e := loadLocale(path)
	if e != nil {
		t.Fatal(e)
	}
	c, src, _ := example(t)
	c.ReverseChargeEU = nil
	r, e := readReport(strings.NewReader(src), c, l, "", "")
	if e != nil {
		t.Fatal(e)
	}
	pdf, e := render(r, c, l)
	if e != nil || !hasText(pdf, "Fattura pro forma") || hasText(pdf, "reverse charge") {
		t.Fatal("custom locale", e)
	}
	c.Supplier[0] = "東京"
	if _, err := render(r, c, l); err == nil {
		t.Error("unsupported glyphs should fail")
	}
	if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadLocale(path); err == nil {
		t.Error("accepted incomplete translation")
	}
}

func TestManualPayment(t *testing.T) {
	c, src, l := example(t)
	c.Payments = nil
	if _, e := readReport(strings.NewReader(src), c, l, "", ""); e == nil {
		t.Fatal("missing payment accepted")
	}
	r, e := readReport(strings.NewReader(src), c, l, "2025-05-02", "123456")
	if e != nil || r.Sales != 5800 || r.Units != 11 || r.Groups["US"].Outside != 4000 {
		t.Fatal(r, e)
	}
}
