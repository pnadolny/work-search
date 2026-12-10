// Package pdf populates the Texas Workforce Commission Work Search Activity Log PDF.
package pdf

import (
	"bytes"
	"compress/zlib"
	_ "embed"
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"

	"work-search/internal/store"
)

//go:embed work-search-log-twc.pdf
var templatePDF []byte

const (
	pageObjID     = 768
	pagesObjID    = 756
	catalogObjID  = 767
	origXRefOff   = 116
	firstNewObjID = 872
	rowsPerPage   = 5
)

const origPageContents = "[770 0 R 771 0 R 772 0 R 773 0 R 774 0 R 775 0 R 776 0 R 777 0 R]"
const origPageFonts = "/C2_0 818 0 R/C2_1 823 0 R/C2_10 828 0 R/C2_2 830 0 R/C2_3 832 0 R/C2_4 837 0 R/C2_5 839 0 R/C2_6 844 0 R/C2_7 849 0 R/C2_8 851 0 R/C2_9 853 0 R/T1_0 854 0 R/T1_1 855 0 R/TT0 858 0 R/TT1 860 0 R/TT2 862 0 R/TT3 864 0 R/TT4 866 0 R"

type rowCoords struct {
	yDate      float64
	yActivity  float64
	yJobType   float64
	yName      float64
	yAddress   float64
	yCityState float64
	yPhone     float64
	yPerson    float64
	yByMailBox float64
	yEmailBox  float64
	yFaxBox    float64
	yHiredBox  float64
	yStartDate float64
	yAppFiled  float64
	yOtherBox  float64
}

var rows = [rowsPerPage]rowCoords{
	{
		yDate: 437, yActivity: 403, yJobType: 382,
		yName: 437, yAddress: 422, yCityState: 403, yPhone: 382,
		yPerson: 440, yByMailBox: 422, yEmailBox: 403, yFaxBox: 382,
		yHiredBox: 437, yStartDate: 420, yAppFiled: 403, yOtherBox: 382,
	},
	{
		yDate: 358, yActivity: 325, yJobType: 304,
		yName: 363, yAddress: 344, yCityState: 325, yPhone: 304,
		yPerson: 362, yByMailBox: 342, yEmailBox: 325, yFaxBox: 304,
		yHiredBox: 358, yStartDate: 343, yAppFiled: 325, yOtherBox: 304,
	},
	{
		yDate: 281, yActivity: 248, yJobType: 228,
		yName: 286, yAddress: 267, yCityState: 248, yPhone: 228,
		yPerson: 282, yByMailBox: 263, yEmailBox: 245, yFaxBox: 227,
		yHiredBox: 282, yStartDate: 266, yAppFiled: 248, yOtherBox: 227,
	},
	{
		yDate: 204, yActivity: 171, yJobType: 152,
		yName: 210, yAddress: 190, yCityState: 171, yPhone: 152,
		yPerson: 206, yByMailBox: 187, yEmailBox: 168, yFaxBox: 151,
		yHiredBox: 206, yStartDate: 189, yAppFiled: 171, yOtherBox: 151,
	},
	{
		yDate: 127, yActivity: 93, yJobType: 72,
		yName: 132, yAddress: 112, yCityState: 93, yPhone: 72,
		yPerson: 131, yByMailBox: 109, yEmailBox: 93, yFaxBox: 72,
		yHiredBox: 128, yStartDate: 113, yAppFiled: 93, yOtherBox: 72,
	},
}

// Populate fills a copy of work-search-log-twc.pdf with the given week's applications.
// TWC-use-only fields are intentionally left blank.
func Populate(claimantName, ssn, weekSunday, weekSaturday string, requiredSearches int, apps []store.Application) ([]byte, error) {
	numPages := (len(apps) + rowsPerPage - 1) / rowsPerPage
	if numPages == 0 {
		numPages = 1
	}

	var buf bytes.Buffer
	buf.Write(templatePDF)
	if !bytes.HasSuffix(templatePDF, []byte("\n")) {
		buf.WriteByte('\n')
	}

	type xrefEntry struct {
		id     int
		offset int
	}
	var entries []xrefEntry

	writeObj := func(id int, body []byte) {
		entries = append(entries, xrefEntry{id: id, offset: buf.Len()})
		fmt.Fprintf(&buf, "%d 0 obj\n", id)
		buf.Write(body)
		buf.WriteString("\nendobj\n")
	}

	fontObjID := firstNewObjID
	writeObj(fontObjID, []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>"))

	nextID := fontObjID + 1
	var pageIDs []int

	for p := 0; p < numPages; p++ {
		start := p * rowsPerPage
		end := start + rowsPerPage
		if end > len(apps) {
			end = len(apps)
		}
		var chunk []store.Application
		if start < len(apps) {
			chunk = apps[start:end]
		}

		streamData := buildOverlayStream(claimantName, ssn, weekSunday, weekSaturday, requiredSearches, chunk)
		compressed, err := zlibCompress(streamData)
		if err != nil {
			return nil, err
		}

		contentID := nextID
		nextID++
		var streamObj bytes.Buffer
		fmt.Fprintf(&streamObj, "<< /Filter /FlateDecode /Length %d >>\nstream\n", len(compressed))
		streamObj.Write(compressed)
		streamObj.WriteString("\nendstream")
		writeObj(contentID, streamObj.Bytes())

		if numPages == 1 {
			pageDict := buildPageDict(contentID, fontObjID)
			writeObj(pageObjID, []byte(pageDict))
			pageIDs = append(pageIDs, pageObjID)
		} else {
			pID := nextID
			nextID++
			pageDict := buildPageDict(contentID, fontObjID)
			writeObj(pID, []byte(pageDict))
			pageIDs = append(pageIDs, pID)
		}
	}

	if numPages > 1 {
		var kids strings.Builder
		kids.WriteByte('[')
		for i, id := range pageIDs {
			if i > 0 {
				kids.WriteByte(' ')
			}
			fmt.Fprintf(&kids, "%d 0 R", id)
		}
		kids.WriteByte(']')
		pagesDict := fmt.Sprintf("<< /Type /Pages /Count %d /Kids %s >>", numPages, kids.String())
		writeObj(pagesObjID, []byte(pagesDict))
	}

	// Build XRef stream covering all newly written/updated objects.
	xrefID := nextID
	entries = append(entries, xrefEntry{id: xrefID, offset: buf.Len()})

	// Sort entries by object ID for /Index array.
	for i := 0; i < len(entries); i++ {
		for j := i + 1; j < len(entries); j++ {
			if entries[j].id < entries[i].id {
				entries[i], entries[j] = entries[j], entries[i]
			}
		}
	}

	var indexBuf strings.Builder
	var xrefRaw bytes.Buffer
	indexBuf.WriteByte('[')
	i := 0
	firstRun := true
	for i < len(entries) {
		runStart := entries[i].id
		runLen := 0
		for i+runLen < len(entries) && entries[i+runLen].id == runStart+runLen {
			e := entries[i+runLen]
			xrefRaw.WriteByte(1) // type 1: in-use uncompressed object at byte offset
			var off [4]byte
			binary.BigEndian.PutUint32(off[:], uint32(e.offset))
			xrefRaw.Write(off[:])
			xrefRaw.WriteByte(0) // generation 0
			runLen++
		}
		if !firstRun {
			indexBuf.WriteByte(' ')
		}
		fmt.Fprintf(&indexBuf, "%d %d", runStart, runLen)
		firstRun = false
		i += runLen
	}
	indexBuf.WriteByte(']')

	xrefOffset := entries[len(entries)-1].offset
	fmt.Fprintf(&buf, "%d 0 obj\n<< /Type /XRef /Size %d /Root %d 0 R /Prev %d /Index %s /W [1 4 1] /Length %d >>\nstream\n",
		xrefID, xrefID+1, catalogObjID, origXRefOff, indexBuf.String(), xrefRaw.Len())
	buf.Write(xrefRaw.Bytes())
	buf.WriteString("\nendstream\nendobj\nstartxref\n")
	buf.WriteString(strconv.Itoa(xrefOffset))
	buf.WriteString("\n%%EOF\n")

	return buf.Bytes(), nil
}

func buildPageDict(overlayContentID, fontObjID int) string {
	contents := strings.TrimSuffix(origPageContents, "]") + fmt.Sprintf(" %d 0 R]", overlayContentID)
	fonts := origPageFonts + fmt.Sprintf("/F_TWC %d 0 R", fontObjID)
	return fmt.Sprintf(
		"<< /Type /Page /Parent %d 0 R /MediaBox [0 0 792 612] /CropBox [0 0 792 612] /Group << /CS /DeviceRGB /S /Transparency /Type /Group >> /Rotate 0 /Tabs /S /Contents %s /Resources << /Font << %s >> /ProcSet [/PDF /Text] >> >>",
		pagesObjID, contents, fonts,
	)
}

func buildOverlayStream(claimantName, ssn, weekSunday, weekSaturday string, requiredSearches int, apps []store.Application) []byte {
	var s bytes.Buffer
	// Header fields
	drawText(&s, 62, 551, 10, truncate(claimantName, 45))
	drawText(&s, 112, 534, 10, truncate(ssn, 20))
	drawText(&s, 415, 551, 10, formatTWCDate(weekSunday))
	drawText(&s, 563, 551, 10, formatTWCDate(weekSaturday))
	if requiredSearches > 0 {
		drawText(&s, 520, 534, 10, strconv.Itoa(requiredSearches))
	}

	for i, a := range apps {
		if i >= rowsPerPage {
			break
		}
		rc := rows[i]

		// Column 1: Date, Work Search Activity, Type of Job
		drawText(&s, 84, rc.yDate, 9, formatTWCDate(a.AppliedOn))
		drawText(&s, 104, rc.yActivity, 8.5, truncate(a.Activity, 25))
		drawText(&s, 70, rc.yJobType, 8.5, truncate(a.JobType, 32))

		// Column 2: Employer Name, Address, City/State/Zip, Phone
		drawText(&s, 265, rc.yName, 8.5, truncate(a.Company, 36))
		drawText(&s, 270, rc.yAddress, 8.5, truncate(a.EmployerAddress, 35))
		drawText(&s, 314, rc.yCityState, 8.5, truncate(a.EmployerCityStateZip, 26))
		drawText(&s, 315, rc.yPhone, 8.5, truncate(a.EmployerPhone, 24))

		// Column 3: Person Contacted, By Mail, Email, Fax #
		drawText(&s, 524, rc.yPerson, 8.5, truncate(a.PersonContacted, 16))
		if a.ContactByMail {
			drawCheck(&s, 463.5, rc.yByMailBox)
		}
		if a.ContactEmail {
			drawCheck(&s, 463.5, rc.yEmailBox)
		}
		if a.ContactFax {
			drawCheck(&s, 463.5, rc.yFaxBox)
		}

		// Column 4: Results
		if a.ResultHired {
			drawCheck(&s, 616.5, rc.yHiredBox)
		}
		if a.ResultNotHiring {
			drawCheck(&s, 670.0, rc.yHiredBox)
		}
		if a.StartDate != "" {
			drawText(&s, 652, rc.yStartDate, 8.5, formatTWCDate(a.StartDate))
		}
		if a.ResultApplicationFiled {
			drawCheck(&s, 616.5, rc.yAppFiled)
		}
		if a.ResultOther {
			drawCheck(&s, 616.5, rc.yOtherBox)
		}
	}
	return s.Bytes()
}

func drawText(buf *bytes.Buffer, x, y, size float64, text string) {
	if text == "" {
		return
	}
	fmt.Fprintf(buf, "BT /F_TWC %.1f Tf 0 0 0 rg 1 0 0 1 %.1f %.1f Tm (%s) Tj ET\n",
		size, x, y, escapePDFString(text))
}

func drawCheck(buf *bytes.Buffer, x, y float64) {
	fmt.Fprintf(buf, "q 1.1 w 0 0 0 RG %.1f %.1f m %.1f %.1f l %.1f %.1f l S Q\n",
		x, y+3.0, x+2.2, y+0.6, x+6.2, y+6.0)
}

func escapePDFString(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '(':
			b.WriteString(`\(`)
		case ')':
			b.WriteString(`\)`)
		default:
			if r >= 32 && r <= 126 {
				b.WriteRune(r)
			} else if r >= 128 && r <= 255 {
				b.WriteByte(byte(r))
			} else {
				b.WriteByte('?')
			}
		}
	}
	return b.String()
}

func formatTWCDate(yyyyMMdd string) string {
	if len(yyyyMMdd) != 10 || yyyyMMdd[4] != '-' || yyyyMMdd[7] != '-' {
		return yyyyMMdd
	}
	return yyyyMMdd[5:7] + "/" + yyyyMMdd[8:10] + "/" + yyyyMMdd[0:4]
}

func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max <= 3 {
		return string(r[:max])
	}
	return string(r[:max-3]) + "..."
}

func zlibCompress(data []byte) ([]byte, error) {
	var b bytes.Buffer
	w := zlib.NewWriter(&b)
	if _, err := w.Write(data); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
