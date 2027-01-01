// Command appstore-sales-invoices renders a local pro forma invoice from an Apple payout CSV.
package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"

	"github.com/spf13/cobra"
)

//go:embed locales/*.json fonts/*.ttf fonts/metrics.json fonts/OFL.txt
var assets embed.FS

// Release archives and Homebrew set this at build time.
var version string

func cliVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return strings.TrimPrefix(info.Main.Version, "v")
	}
	return "(devel)"
}

type locale struct {
	Months  []string
	Regions map[string]string
	Reverse []string
	Labels  map[string]string
}

func (l locale) err(key string) error { return errors.New(l.Labels[key]) }

func loadLocale(name string) (locale, error) {
	var l locale
	var raw []byte
	var err error
	if strings.HasSuffix(name, ".json") {
		raw, err = os.ReadFile(name)
	} else if filepath.Base(name) == name {
		raw, err = assets.ReadFile("locales/" + name + ".json")
	} else {
		return l, errors.New("invalid locale")
	}
	if err != nil {
		return l, err
	}
	var obj, ref map[string]json.RawMessage
	en, _ := assets.ReadFile("locales/en.json")
	if err = json.Unmarshal(en, &ref); err != nil {
		return l, err
	}
	if err = json.Unmarshal(raw, &obj); err != nil {
		return l, err
	}
	if err = json.Unmarshal(raw, &l); err != nil {
		return l, err
	}
	l.Labels = map[string]string{}
	for k := range ref {
		if k == "months" || k == "regions" || k == "reverse" {
			continue
		}
		var v string
		if json.Unmarshal(obj[k], &v) != nil || v == "" {
			return l, fmt.Errorf("missing translation: %s", k)
		}
		l.Labels[k] = v
	}
	if len(l.Months) != 12 || len(l.Regions) == 0 || len(l.Reverse) == 0 || !strings.Contains(l.Labels["intro"], "{period}") || l.Labels["decimal"] == l.Labels["group"] {
		return l, errors.New("invalid locale structure")
	}
	for _, s := range append(l.Months, l.Reverse...) {
		if s == "" {
			return l, errors.New("empty translation")
		}
	}
	for _, part := range []string{"{yyyy}", "{mm}", "{dd}"} {
		if !strings.Contains(l.Labels["date"], part) {
			return l, errors.New("invalid date template")
		}
	}
	return l, nil
}

func (l locale) money(v cents) string {
	if v < 0 {
		return "-" + l.money(-v)
	}
	integer, frac, _ := strings.Cut(v.String(), ".")
	for i := len(integer) - 3; i > 0; i -= 3 {
		integer = integer[:i] + l.Labels["group"] + integer[i:]
	}
	return integer + l.Labels["decimal"] + frac
}

func saveNew(path string, pdf []byte, l locale) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("%w: %s", l.err("exists"), path)
	}
	if err != nil {
		return err
	}
	_, writeErr := f.Write(pdf)
	if err = errors.Join(writeErr, f.Close()); err != nil {
		os.Remove(path)
	}
	return err
}

func run(args []string, out io.Writer) error {
	lang := "en"
	for i, s := range args {
		if s == "--" {
			break
		}
		if s == "--lang" && i+1 < len(args) {
			lang = args[i+1]
		}
		if strings.HasPrefix(s, "--lang=") {
			lang = strings.TrimPrefix(s, "--lang=")
		}
	}
	l, err := loadLocale(lang)
	if err != nil {
		return err
	}
	t := l.Labels
	var settings, dir, date, tx string
	var dry, machine bool
	cmd := &cobra.Command{
		Use: filepath.Base(os.Args[0]) + " REPORT.csv --config CONFIG.json", Short: t["usage"], SilenceUsage: true, SilenceErrors: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 || settings == "" {
				return errors.New(cmd.Use)
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			raw, err := os.ReadFile(settings)
			if err != nil {
				return err
			}
			var c config
			if json.Unmarshal(raw, &c) != nil {
				return l.err("invalid")
			}
			in, err := os.Open(args[0])
			if err != nil {
				return err
			}
			defer in.Close()
			data, err := io.ReadAll(io.LimitReader(in, (5<<20)+1))
			if err != nil {
				return err
			}
			if len(data) > 5<<20 {
				return l.err("invalid")
			}
			r, err := readReport(bytes.NewReader(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})), c, l, date, tx)
			if err != nil {
				return err
			}
			pdf, err := render(r, c, l)
			if err != nil {
				return err
			}
			path := filepath.Join(dir, r.Number+".pdf")
			status := t["checked"]
			if !dry {
				if err = saveNew(path, pdf, l); err != nil {
					return err
				}
				status = t["created"]
			}
			if machine {
				return json.NewEncoder(out).Encode(struct {
					report
					Path string `json:"path"`
					Dry  bool   `json:"dry_run"`
				}{r, path, dry})
			}
			_, err = fmt.Fprintf(out, "%s: %s (%s EUR)\n", status, path, l.money(r.EUR))
			return err
		},
	}
	cmd.Version = cliVersion()
	cmd.SetOut(out)
	cmd.SetArgs(args)
	cmd.SetUsageTemplate("{{.Use}}\n\n{{.LocalFlags.FlagUsages}}")
	flags := cmd.Flags()
	flags.StringVar(&lang, "lang", "en", t["language"])
	flags.StringVar(&settings, "config", "", t["config"])
	flags.StringVar(&dir, "output-dir", "out", t["output"])
	flags.StringVar(&date, "payment-date", "", t["paymentDate"])
	flags.StringVar(&tx, "transaction-id", "", t["transactionId"])
	flags.BoolVar(&dry, "dry-run", false, t["preview"])
	flags.BoolVar(&machine, "json", false, t["json"])
	flags.BoolP("help", "h", false, t["help"])
	return cmd.Execute()
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
