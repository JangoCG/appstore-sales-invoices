package main

import (
	"bytes"
	"compress/zlib"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/text/encoding/charmap"
)

// DIN 5008 form B. Coordinates in millimetres, type and line weights in points.
const (
	mm      = 72 / 25.4
	ink     = 0.095
	muted   = 0.45
	regular = 0
	medium  = 1
	semi    = 2
)

var faces = []string{"Inter-Regular", "Inter-Medium", "Inter-SemiBold"}

type metrics struct {
	Bbox, Vertical, Widths []int
	Cap                    int
}

type page struct {
	bytes.Buffer
	fonts map[string]metrics
	err   error
}

func (p *page) line(y, start, end, gray, weight float64) {
	fmt.Fprintf(p, "%.3f G %.3f w %.3f %.3f m %.3f %.3f l S\n", gray, weight, start*mm, (297-y)*mm, end*mm, (297-y)*mm)
}

// A negative width anchors text to the right edge of its column.
func (p *page) text(x, y float64, value string, size float64, face int, gray, width float64) {
	if p.err != nil {
		return
	}
	data, err := charmap.Windows1252.NewEncoder().String(value)
	if err != nil {
		p.err = err
		return
	}
	tracking := 0.0
	if size == 11 {
		tracking = -0.01
	} else if size == 17 {
		tracking = -0.02
	}
	em := 0.0
	for _, b := range []byte(data) {
		if b < 32 || b == 127 {
			p.err = fmt.Errorf("control character")
			return
		}
		em += float64(p.fonts[faces[face]].Widths[int(b)-32])/1000 + tracking
	}
	em -= tracking
	end := width < 0
	if end {
		width = -width
	}
	if em*size > width*mm {
		size = width * mm / em
	}
	if size < 6.4 {
		p.err = fmt.Errorf("column overflow")
		return
	}
	if end {
		x -= em * size / mm
	}
	fmt.Fprintf(p, "BT %.3f g /F%d %.3f Tf %.3f Tc %.3f %.3f Td <%x> Tj ET\n", gray, face+1, size, size*tracking, x*mm, (297-y)*mm, data)
}

func render(r report, c config, l locale) ([]byte, error) {
	p := &page{}
	fonts, err := assets.ReadFile("fonts/metrics.json")
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(fonts, &p.fonts); err != nil {
		return nil, err
	}
	t := l.Labels
	if len(r.Order) < 1 || len(r.Order) > 3 {
		return nil, l.err("layoutError")
	}
	name, street, city, vat := c.Supplier[0], c.Supplier[1], c.Supplier[2], c.Supplier[3]
	month, _ := strconv.Atoi(r.Period[5:])
	period := l.Months[month-1] + " " + r.Period[:4]
	paid := strings.NewReplacer("{yyyy}", r.Date[:4], "{mm}", r.Date[5:7], "{dd}", r.Date[8:]).Replace(t["date"])
	for _, y := range []float64{105, 148.5, 210} {
		end := 9.0
		if y == 148.5 {
			end = 11
		}
		p.line(y, 5, end, 0.635, 0.2*mm)
	}
	p.text(25, 20.25, name, 11, semi, ink, 165)
	multiple := len(r.Order) > 1
	var recipient []string
	addresses := map[string][]string{}
	for _, k := range r.Order {
		for _, s := range c.Addresses[k] {
			if strings.TrimSpace(s) == "" {
				return nil, l.err("invalid")
			}
			addresses[k] = append(addresses[k], strings.Replace(s, "VAT ID:", t["vat"], 1))
		}
		if multiple {
			recipient = append(recipient, addresses[k][0])
		} else {
			recipient = addresses[k]
		}
	}
	shortCity, _, _ := strings.Cut(city, ", ")
	p.text(25, 59, strings.Join([]string{name, street, shortCity}, " · "), 6.5, regular, muted, 80)
	step := min(4.85, 22.5/float64(max(1, len(recipient)-1)))
	for i, line := range recipient {
		weight := regular
		if multiple || i == 0 {
			weight = medium
		}
		p.text(25, 66.3+float64(i)*step, line, 9.5, weight, ink, 80)
	}
	for i, pair := range [][2]string{{"number", r.Number}, {"period", period}, {"paid", paid}, {"transaction", r.Transaction}} {
		y := 53.1 + float64(i)*4.62
		p.text(125, y, t[pair[0]], 8, regular, muted, 30)
		p.text(157, y, pair[1], 8, regular, ink, 35)
	}
	p.text(25, 104.1, t["title"], 17, semi, ink, 165)
	p.text(25, 115.3, strings.ReplaceAll(t["intro"], "{period}", period), 9, regular, ink, 165)
	p.text(25, 125.5, t["region"], 8, regular, muted, 85)
	p.text(126, 125.5, t["units"], 8, regular, muted, -14)
	p.text(156, 125.5, t["sales"], 8, regular, muted, -28)
	p.text(190, 125.5, t["payout"], 8, regular, muted, -32)
	y := 128.7
	p.line(y, 25, 190, ink, 0.5)
	for _, key := range r.Order {
		g := r.Groups[key]
		y += 5.5
		p.text(25, y, l.Regions[key], 9, regular, ink, 76)
		p.text(126, y, strconv.FormatInt(g.Units, 10), 9, regular, ink, -23)
		p.text(156, y, l.money(g.Sales), 9, regular, ink, -28)
		p.text(190, y, l.money(g.EUR), 9, regular, ink, -32)
		var details []string
		if multiple {
			addr := addresses[key]
			details = append(details, addr[0])
			addr = addr[1:]
			if len(addr) == 3 {
				details = append(details, strings.Join(addr, " · "))
			} else {
				for i := 0; i < len(addr); i += 2 {
					details = append(details, strings.Join(addr[i:min(i+2, len(addr))], " · "))
				}
			}
		}
		for _, src := range g.Sources {
			if src.Currency != "EUR" {
				rate := strings.Replace(src.Rate, ".", t["decimal"], 1)
				details = append(details, fmt.Sprintf("%s %s × %s EUR/%s", l.money(src.Earned), src.Currency, rate, src.Currency))
			}
		}
		for _, s := range details {
			y += 3.85
			p.text(25, y, s, 7.5, regular, muted, 96)
		}
		y += 3.15
		p.line(y, 25, 190, 0.895, 0.5)
	}
	total := func(key string, value cents, face int, gray float64) {
		p.text(102, y, t[key], 9, face, gray, 48)
		p.text(190, y, l.money(value)+" EUR", 9, face, ink, -38)
	}
	y += 7
	total("sum", r.Sales, regular, muted)
	if delta := r.EUR - r.Sales; delta != 0 {
		y += 5.5
		total("difference", delta, regular, muted)
	}
	y += 4
	p.line(y, 102, 190, ink, 0.5)
	y += 6
	total("total", r.EUR, semi, ink)
	y += 12
	p.text(25, y, t["note"], 9, regular, ink, 165)
	if r.Groups["EU"] != nil && c.ReverseChargeEU != nil && *c.ReverseChargeEU {
		y += 2.9
		for _, s := range l.Reverse {
			y += 4.1
			p.text(25, y, s, 8, regular, muted, 165)
		}
	}
	p.text(25, 277, name, 7, regular, ink, 45)
	p.text(25, 280.7, street, 7, regular, muted, 45)
	p.text(25, 284.4, city, 7, regular, muted, 45)
	p.text(94, 277, strings.Replace(vat, "VAT ID ", t["vat"]+" ", 1), 7, regular, muted, 45)
	p.text(141, 277, "App Store Connect", 7, regular, muted, 49)
	p.text(141, 280.7, "Payments and Financial Reports", 7, regular, muted, 49)
	p.text(190, 284.4, "1 / 1", 7, regular, muted, -20)
	if p.err != nil || y > 266 {
		return nil, l.err("layoutError")
	}
	return p.encode()
}

func (p *page) encode() ([]byte, error) {
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595.276 841.890] /Resources << /Font << /F1 4 0 R /F2 7 0 R /F3 10 0 R >> >> /Contents 13 0 R >>",
	}
	for i, face := range faces {
		data, err := assets.ReadFile("fonts/" + face + ".ttf")
		if err != nil {
			return nil, err
		}
		var zip bytes.Buffer
		z := zlib.NewWriter(&zip)
		if _, err = z.Write(data); err != nil {
			return nil, err
		}
		if err = z.Close(); err != nil {
			return nil, err
		}
		m := p.fonts[face]
		descriptor := len(objects) + 2
		objects = append(objects,
			fmt.Sprintf("<< /Type /Font /Subtype /TrueType /BaseFont /%s /Encoding /WinAnsiEncoding /FirstChar 32 /LastChar 255 /Widths %v /FontDescriptor %d 0 R >>", face, m.Widths, descriptor),
			fmt.Sprintf("<< /Type /FontDescriptor /FontName /%s /Flags 32 /FontBBox %v /ItalicAngle 0 /Ascent %d /Descent %d /CapHeight %d /StemV %d /FontFile2 %d 0 R >>", face, m.Bbox, m.Vertical[0], m.Vertical[1], m.Cap, 80+20*i, descriptor+1),
			fmt.Sprintf("<< /Length %d /Length1 %d /Filter /FlateDecode >>\nstream\n%s\nendstream", zip.Len(), len(data), zip.String()))
	}
	objects = append(objects, fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", p.Len(), p.String()))
	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	var offsets []int
	for i, obj := range objects {
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	start := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, pos := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", pos)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, start)
	return out.Bytes(), nil
}
