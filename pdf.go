package main

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"image/png"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
)

var monthNames = [...]string{"Januar", "Februar", "März", "April", "Mai", "Juni", "Juli", "August", "September", "Oktober", "November", "Dezember"}

// Eingebettet, damit auch Namen wie „Wałęsa“ oder „Ionuț“ stimmen und der Zettel überall gleich aussieht.
//
//go:embed fonts/IBMPlexSans-Regular.ttf
var fontRegular []byte

//go:embed fonts/IBMPlexSans-SemiBold.ttf
var fontBold []byte

// Maße in mm. Die Lochung (Mitte 12 mm, Durchmesser 6 mm) reicht bis 15 mm;
// links davon und bis pageLeft bleibt deshalb alles frei.
const (
	pageWidth  = 210.0
	pageHeight = 297.0
	pageLeft   = 25.0
	pageRight  = pageWidth - 15
	bodyWidth  = pageRight - pageLeft
	logoWidth  = 60.0
	logoHeight = 22.0
	rowHeight  = 5.8
)

// Graustufen, damit der Zettel auf jedem Drucker gleich gut lesbar ist.
const (
	inkText  = 28
	inkMuted = 95
	inkLine  = 205
	inkWeek  = 150
	inkFill  = 240
)

const logoPrefix = "data:image/png;base64,"

// decodeLogo liest das Firmenlogo aus den Einstellungen; "" = kein Logo.
func decodeLogo(dataURL string) ([]byte, error) {
	if dataURL == "" {
		return nil, nil
	}
	encoded, ok := strings.CutPrefix(dataURL, logoPrefix)
	if !ok {
		return nil, errors.New("Logo ist kein PNG")
	}
	b, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("Logo nicht lesbar: %w", err)
	}
	if _, err := png.Decode(bytes.NewReader(b)); err != nil {
		return nil, fmt.Errorf("Logo nicht lesbar: %w", err)
	}
	return b, nil
}

// printable entfernt Zeichen wie Emojis, bei denen fpdf abstürzt (jenseits von U+FFFF).
func printable(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r > 0xFFFF {
			return -1
		}
		return r
	}, s))
}

// sheetPDF bündelt die Zeichenhelfer für einen Zettel.
type sheetPDF struct{ *fpdf.Fpdf }

func (p sheetPDF) font(style string, size float64, ink int) {
	p.SetFont("Plex", style, size)
	p.SetTextColor(ink, ink, ink)
}

func (p sheetPDF) text(x, y, w, h float64, s, align string) {
	p.SetXY(x, y)
	p.CellFormat(w, h, s, "", 0, align, false, 0, "")
}

// fitText verkleinert die Schrift, bis s in die Breite passt.
func (p sheetPDF) fitText(x, y, w, h float64, s, style string, size float64) {
	p.font(style, size, inkText)
	if sw := p.GetStringWidth(s); sw > w {
		p.font(style, size*w/sw, inkText)
	}
	p.text(x, y, w, h, s, "L")
}

// note setzt eine Bemerkung einzeilig, lange klein in mehreren Zeilen.
func (p sheetPDF) note(x, y, w, h float64, s string) {
	p.font("", 8.5, inkText)
	if p.GetStringWidth(s) <= w {
		p.text(x, y, w, h, s, "L")
		return
	}
	for size := 6.5; ; size -= 0.25 {
		p.font("", size, inkText)
		lines := p.SplitText(s, w)
		lineH := size * 0.3528 * 1.08
		if total := lineH * float64(len(lines)); total <= h || size <= 3 {
			for i, l := range lines {
				p.text(x, y+(h-total)/2+float64(i)*lineH, w, lineH, l, "L")
			}
			return
		}
	}
}

func (p sheetPDF) line(x1, y1, x2, y2, width float64, ink int) {
	p.SetLineWidth(width)
	p.SetDrawColor(ink, ink, ink)
	p.Line(x1, y1, x2, y2)
}

// BuildPDF erzeugt den Zettel zum Ausdrucken, Abheften und Unterschreiben. logo ist ein PNG oder nil.
func BuildPDF(s SheetRequest, logo []byte) ([]byte, error) {
	rows, total, err := sheetRows(s)
	if err != nil {
		return nil, err
	}
	s.Name, s.PersNr, s.Company = printable(s.Name), printable(s.PersNr), printable(s.Company)
	credit := 0
	for _, d := range s.Days {
		credit += d.CreditMinutes
	}
	period := fmt.Sprintf("%s %d", monthNames[s.Month-1], s.Year)
	p := sheetPDF{fpdf.New("P", "mm", "A4", "")}
	p.AddUTF8FontFromBytes("Plex", "", fontRegular)
	p.AddUTF8FontFromBytes("Plex", "B", fontBold)
	p.SetMargins(0, 0, 0)
	p.SetCellMargin(0)
	p.SetAutoPageBreak(false, 0)
	p.SetTitle(fmt.Sprintf("Arbeitszeitnachweis %s %s", s.Name, period), true)
	p.AddPage()

	// Lochmarke: Blattmitte an den Pfeil des Lochers legen.
	p.line(5, pageHeight/2, 9, pageHeight/2, 0.2, inkWeek)

	if len(logo) > 0 {
		opt := fpdf.ImageOptions{ImageType: "PNG"}
		info := p.RegisterImageOptionsReader("logo", opt, bytes.NewReader(logo))
		if p.Err() {
			return nil, fmt.Errorf("Logo nicht lesbar: %w", p.Error())
		}
		scale := min(logoWidth/info.Width(), logoHeight/info.Height())
		w, h := info.Width()*scale, info.Height()*scale
		p.ImageOptions("logo", pageRight-w, 12, w, h, false, opt, 0, "")
	}

	p.font("B", 20, inkText)
	p.text(pageLeft, 13, 100, 9, "Arbeitszeitnachweis", "L")
	p.font("", 14, inkMuted)
	p.text(pageLeft, 22.5, 100, 7, period, "L")

	const fieldY, gap, nameW, nrW = 37.0, 6.0, 62.0, 26.0
	field := func(x, w float64, label, value string) {
		p.font("", 7.5, inkMuted)
		p.text(x, fieldY, w, 4, label, "L")
		p.fitText(x, fieldY+4, w, 6, value, "B", 11)
	}
	field(pageLeft, nameW, "Name", s.Name)
	field(pageLeft+nameW+gap, nrW, "Personalnummer", s.PersNr)
	field(pageLeft+nameW+nrW+2*gap, bodyWidth-nameW-nrW-2*gap, "Firma", s.Company)

	const pad = 2.0
	cols := []struct {
		head, align string
		w           float64
	}{{"Tag", "L", 20}, {"Beginn", "R", 18}, {"Ende", "R", 18}, {"Pause", "R", 19}, {"Dauer", "R", 19}, {"Kürzel", "C", 17}, {"Bemerkung", "L", 59}}
	const durationCol = 4

	y := 51.0
	p.font("B", 8.5, inkText)
	x := pageLeft
	for _, c := range cols {
		p.text(x+pad, y, c.w-2*pad, 6.5, c.head, c.align)
		x += c.w
	}
	y += 6.5
	top := y

	days := time.Date(s.Year, time.Month(s.Month)+1, 0, 0, 0, 0, 0, time.UTC).Day()
	for i, r := range rows[:days] {
		if r.Weekend {
			p.SetFillColor(inkFill, inkFill, inkFill)
			p.Rect(pageLeft, y, bodyWidth, rowHeight, "F")
		}
		if i > 0 {
			ink, width := inkLine, 0.15
			if strings.HasPrefix(r.Label, "Mo") {
				ink, width = inkWeek, 0.25
			}
			p.line(pageLeft, y, pageRight, y, width, ink)
		}
		weekday, day, _ := strings.Cut(r.Label, ", ")
		p.font("", 9, inkMuted)
		p.text(pageLeft+pad, y, 7, rowHeight, weekday, "L")
		p.font("", 9, inkText)
		p.text(pageLeft+pad+7, y, 8, rowHeight, day, "L")

		x := pageLeft + cols[0].w
		for c, v := range []string{r.Start, r.End, r.Break, r.Duration, r.Code} {
			col := cols[c+1]
			style := ""
			if c+1 >= durationCol {
				style = "B"
			}
			p.font(style, 9, inkText)
			right := col.w - 2*pad
			if c+1 == durationCol && r.Credit != "" {
				size := 9.0
				if v != "" { // teils gearbeitet, teils bezahlt frei: beides nebeneinander
					size = 7.5
				}
				p.font(style, size, inkText)
				vw := p.GetStringWidth(v)
				p.text(x+pad, y, right, rowHeight, v, "L")
				p.font("", size, inkMuted)
				p.text(x+pad+vw, y, right-vw, rowHeight, r.Credit, "R")
			} else {
				p.text(x+pad, y, right, rowHeight, v, col.align)
			}
			x += col.w
		}
		p.note(x+pad, y, cols[len(cols)-1].w-2*pad, rowHeight, printable(r.Note))
		y += rowHeight
	}

	// Spaltenlinien geben Halt, wenn Zeiten von Hand eingetragen werden.
	x = pageLeft
	for _, c := range cols[:len(cols)-1] {
		x += c.w
		p.line(x, top, x, y, 0.15, inkLine)
	}
	p.line(pageLeft, top, pageRight, top, 0.4, inkText)
	p.line(pageLeft, y, pageRight, y, 0.4, inkText)

	sumRight := pageLeft
	for _, c := range cols[:durationCol+1] {
		sumRight += c.w
	}
	sum := func(y, h float64, style string, size float64, label string, min int) {
		p.font(style, size, inkText)
		p.text(pageLeft+pad, y, 30, h, label, "L")
		p.text(sumRight-pad-30, y, 30, h, clock(min), "R")
	}
	if credit == 0 {
		sum(y+1, 7, "B", 11, "Summe", total)
	} else {
		// Der Zettel weist Arbeitszeit nach; die bezahlte Zeit ist nur Zusatzinfo.
		sum(y+0.8, 6, "B", 11, "Gearbeitet", total)
		p.font("", 8, inkMuted)
		p.text(pageLeft+pad, y+6.6, 80, 4, "Bezahlt, mit Krank, Urlaub, Feiertag (in Klammern)", "L")
		p.text(sumRight-pad-30, y+6.6, 30, 4, clock(total+credit), "R")
	}

	// Der Fuß steht in jedem Monat an derselben Stelle.
	p.font("", 8, inkText)
	p.text(pageLeft, 252, bodyWidth, 4, noteLine, "L")

	const signY = 270.0
	sign := func(x, w float64, label string) {
		p.line(x, signY, x+w, signY, 0.25, inkText)
		p.font("", 7.5, inkMuted)
		p.text(x, signY+1, w, 4, label, "L")
	}
	const half = (bodyWidth - 10) / 2
	for i, who := range []string{"Unterschrift Arbeitnehmer/in", "Unterschrift Arbeitgeber/in"} {
		x := pageLeft + float64(i)*(half+10)
		sign(x, 22, "Datum")
		sign(x+25, half-25, who)
	}

	p.font("", 7, inkMuted)
	p.text(pageLeft, 281, bodyWidth, 4, "Kürzel: K Krank · U Urlaub · UU unbezahlter Urlaub · F Feiertag · SA stundenweise abwesend · SU stundenweise Urlaub", "L")

	var buf bytes.Buffer
	if err := p.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
