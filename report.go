package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// All money is held in hundredths. JSON retains exactly two fractional digits.
type cents int64

func (v cents) String() string {
	if v < 0 {
		return "-" + (-v).String()
	}
	return fmt.Sprintf("%d.%02d", v/100, v%100)
}

func (v cents) MarshalJSON() ([]byte, error) { return json.Marshal(v.String()) }

type payment struct {
	Date, ID string
	EUR      map[string]string
}

type config struct {
	Supplier        []string
	Bank            string
	Regions         map[string]string
	Addresses       map[string][]string
	Payments        map[string]payment
	ReverseChargeEU *bool `json:"reverse_charge_eu"`
}

type source struct {
	Currency string `json:"currency"`
	Earned   cents  `json:"earned"`
	Rate     string `json:"rate"`
}

type group struct {
	Units   int64    `json:"units"`
	EUR     cents    `json:"eur"`
	Sales   cents    `json:"sales_eur"`
	Outside cents    `json:"outside_sales_eur"`
	Sources []source `json:"sources"`
}

type report struct {
	Period      string            `json:"period"`
	Number      string            `json:"number"`
	Date        string            `json:"date"`
	Transaction string            `json:"transaction"`
	Groups      map[string]*group `json:"groups"`
	Order       []string          `json:"-"`
	Units       int64             `json:"units"`
	EUR         cents             `json:"eur"`
	Sales       cents             `json:"sales_eur"`
}

var (
	titlePattern    = regexp.MustCompile(`^iTunes Connect - Payments and Financial Reports\s+\(([A-Za-z]+), ([0-9]{4})\)$`)
	moneyPattern    = regexp.MustCompile(`^-?[0-9]{1,10}(\.[0-9]{1,2})?$`)
	ratePattern     = regexp.MustCompile(`^[0-9]{1,5}(\.[0-9]{1,12})?$`)
	currencyPattern = regexp.MustCompile(`\(([A-Z]{3})\)$`)
	idPattern       = regexp.MustCompile(`^[0-9]{1,20}$`)
)

func amount(s string) (cents, bool) {
	if !moneyPattern.MatchString(s) {
		return 0, false
	}
	a, b, _ := strings.Cut(s, ".")
	n, err := strconv.ParseInt(a+(b + "00")[:2], 10, 64)
	return cents(n), err == nil
}

// Apple's published FX rate is rounded. Allow half of its last decimal place
// plus half a euro cent. Keep Apple's exact proceeds when nothing was deducted.
func convert(earned, owed, payout cents, rate, currency string) (cents, bool) {
	if !ratePattern.MatchString(rate) {
		return 0, false
	}
	fx, ok := new(big.Rat).SetString(rate)
	if !ok || fx.Sign() <= 0 {
		return 0, false
	}
	if currency == "EUR" {
		return earned, fx.Cmp(big.NewRat(1, 1)) == 0 && owed == payout
	}
	scale := int64(1)
	_, frac, _ := strings.Cut(rate, ".")
	for range frac {
		scale *= 10
	}
	product := func(v cents) *big.Rat { return new(big.Rat).Mul(big.NewRat(int64(v), 1), fx) }
	diff := new(big.Rat).Sub(product(owed), big.NewRat(int64(payout), 1))
	tolerance := new(big.Rat).Abs(big.NewRat(int64(owed), scale*2))
	tolerance.Add(tolerance, big.NewRat(1, 2))
	if diff.Abs(diff).Cmp(tolerance) > 0 {
		return 0, false
	}
	if earned == owed {
		return payout, true
	}
	rounded, err := strconv.ParseInt(product(earned).FloatString(0), 10, 64)
	return cents(rounded), err == nil && rounded < 1e14 && rounded > -1e14
}

func readReport(in io.Reader, c config, l locale, date, tx string) (report, error) {
	var r report
	invalid := l.err("invalid")
	if len(c.Supplier) != 4 || strings.TrimSpace(c.Supplier[0]) == "" || strings.TrimSpace(c.Bank) == "" {
		return r, invalid
	}
	reader := csv.NewReader(in)
	reader.FieldsPerRecord = -1
	var rows [][]string
	for {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil || len(rows) >= 1000 {
			return r, invalid
		}
		for i, s := range row {
			row[i] = strings.TrimSpace(s)
		}
		if strings.Join(row, "") != "" {
			rows = append(rows, row)
		}
	}
	if len(rows) < 5 {
		return r, invalid
	}
	m := titlePattern.FindStringSubmatch(rows[0][0])
	if m == nil {
		return r, invalid
	}
	period, err := time.Parse("January 2006", m[1]+" "+m[2])
	if err != nil {
		return r, invalid
	}
	r.Period = period.Format("2006-01")
	r.Number = "PF-ASC-" + r.Period
	if strings.Join(rows[len(rows)-1], "") != "Paid to "+c.Bank {
		return r, l.err("bankError")
	}
	columns := map[string]int{}
	for i, k := range rows[1] {
		if k == "" {
			continue
		}
		if _, ok := columns[k]; ok {
			return r, invalid
		}
		columns[k] = i
	}
	r.Groups = map[string]*group{}
	seen := map[string]bool{}
	for _, row := range rows[2 : len(rows)-2] {
		get := func(k string) string {
			if i, ok := columns[k]; ok && i < len(row) {
				return row[i]
			}
			return ""
		}
		name := get("Country or Region (Currency)")
		key := c.Regions[name]
		curr := currencyPattern.FindStringSubmatch(name)
		if curr == nil || seen[name] || key == "" || l.Regions[key] == "" || len(c.Addresses[key]) < 1 || len(c.Addresses[key]) > 7 {
			return r, l.err("regionError")
		}
		seen[name] = true
		n, e := strconv.ParseInt(get("Units Sold"), 10, 32)
		earned, a := amount(get("Earned"))
		owed, b := amount(get("Total Owed"))
		payout, d := amount(get("Proceeds"))
		if e != nil || !a || !b || !d || get("Bank Account Currency") != "EUR" {
			return r, invalid
		}
		rate := get("Exchange Rate")
		sales, ok := convert(earned, owed, payout, rate, curr[1])
		if !ok {
			return r, l.err("rateError")
		}
		g := r.Groups[key]
		if g == nil {
			g = &group{}
			r.Groups[key] = g
			r.Order = append(r.Order, key)
		}
		g.Units += n
		g.EUR += payout
		g.Sales += sales
		g.Sources = append(g.Sources, source{curr[1], earned, rate})
		r.Units += n
		r.EUR += payout
		r.Sales += sales
	}
	if r.EUR <= 0 || strings.Join(rows[len(rows)-2], "") != r.EUR.String()+" EUR" {
		return r, l.err("sumError")
	}
	p, known := c.Payments[r.Period]
	bad := l.err("paymentError")
	if known && len(p.EUR) != len(r.Groups) {
		return r, bad
	}
	for k, g := range r.Groups {
		g.Outside = r.Sales - g.Sales
		if expected, ok := amount(p.EUR[k]); known && (!ok || expected != g.EUR) {
			return r, bad
		}
	}
	if date == "" {
		date = p.Date
	}
	if tx == "" {
		tx = p.ID
	}
	paid, e := time.Parse("2006-01-02", date)
	if e != nil || paid.Before(period) || !idPattern.MatchString(tx) || known && (date != p.Date || tx != p.ID) {
		return r, bad
	}
	for month, q := range c.Payments {
		if month != r.Period && q.ID == tx {
			return r, bad
		}
	}
	r.Date = date
	r.Transaction = tx
	return r, nil
}
