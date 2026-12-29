package data

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	appauth "growforecast/internal/modules/app/auth"
	appsubscription "growforecast/internal/modules/app/subscription"
	httpx "growforecast/internal/platform/httpx"
	"io"
	"net/http"
	"strconv"
	"strings"
)

type Handler struct {
	DB    *pgxpool.Pool
	Plans *appsubscription.Service
}

func exportRows(s *Handler, r *http.Request) ([][]string, error) {
	rows, e := s.DB.Query(r.Context(), `SELECT 'plant',p.name,p.variety,p.container_size,p.default_grow_days::text,p.space_units::text,'','','','' FROM plants p WHERE p.nursery_id=$1 UNION ALL SELECT 'batch',p.name,p.variety,p.container_size,b.started_quantity::text,b.current_quantity::text,b.expected_yield::text,b.started_at::text,b.expected_ready_at::text,b.status FROM production_batches b JOIN plants p ON p.id=b.plant_id WHERE b.nursery_id=$1 ORDER BY 1,2`, appauth.NurseryID(r))
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := [][]string{{"record_type", "plant_name", "variety", "container_size", "value_1", "value_2", "value_3", "started_at", "expected_ready_at", "status"}}
	for rows.Next() {
		v := make([]string, 10)
		ptr := make([]any, 10)
		for i := range v {
			ptr[i] = &v[i]
		}
		if e = rows.Scan(ptr...); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Handler) DataExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		httpx.MethodNotAllowed(w)
		return
	}
	if !s.Plans.AllowFeature(w, r, appsubscription.FeatureSpreadsheetExport) {
		return
	}
	rows, e := exportRows(s, r)
	if e != nil {
		httpx.Internal(w, e)
		return
	}
	format := r.URL.Query().Get("format")
	if format == "xlsx" {
		data, e := makeXLSX(rows)
		if e != nil {
			httpx.Internal(w, e)
			return
		}
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		w.Header().Set("Content-Disposition", `attachment; filename="growforecast-export.xlsx"`)
		w.Write(data)
		return
	}
	var b bytes.Buffer
	cw := csv.NewWriter(&b)
	_ = cw.WriteAll(rows)
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="growforecast-export.csv"`)
	w.Write(b.Bytes())
}

func xmlEscape(v string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(v))
	return b.String()
}

func makeXLSX(rows [][]string) ([]byte, error) {
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	files := map[string]string{"[Content_Types].xml": `<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/></Types>`, "_rels/.rels": `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`, "xl/workbook.xml": `<?xml version="1.0"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="GrowForecast" sheetId="1" r:id="rId1"/></sheets></workbook>`, "xl/_rels/workbook.xml.rels": `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/></Relationships>`}
	var sheet strings.Builder
	sheet.WriteString(`<?xml version="1.0"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
	for i, row := range rows {
		sheet.WriteString(fmt.Sprintf(`<row r="%d">`, i+1))
		for _, v := range row {
			sheet.WriteString(`<c t="inlineStr"><is><t>` + xmlEscape(v) + `</t></is></c>`)
		}
		sheet.WriteString(`</row>`)
	}
	sheet.WriteString(`</sheetData></worksheet>`)
	files["xl/worksheets/sheet1.xml"] = sheet.String()
	for name, content := range files {
		f, e := z.Create(name)
		if e != nil {
			return nil, e
		}
		if _, e = f.Write([]byte(content)); e != nil {
			return nil, e
		}
	}
	if e := z.Close(); e != nil {
		return nil, e
	}
	return out.Bytes(), nil
}

func (s *Handler) DataImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpx.MethodNotAllowed(w)
		return
	}
	if !s.Plans.AllowFeature(w, r, appsubscription.FeatureSpreadsheetImport) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
	if e := r.ParseMultipartForm(8 << 20); e != nil {
		httpx.WriteError(w, 413, "file_too_large", "Import file must be smaller than 8 MB", nil)
		return
	}
	f, h, e := r.FormFile("file")
	if e != nil {
		httpx.Validation(w, map[string]string{"file": "Choose a CSV file"})
		return
	}
	defer f.Close()
	var records [][]string
	if strings.HasSuffix(strings.ToLower(h.Filename), ".xlsx") {
		records, e = readXLSX(f)
	} else if strings.HasSuffix(strings.ToLower(h.Filename), ".csv") {
		records, e = csv.NewReader(f).ReadAll()
	} else {
		httpx.Validation(w, map[string]string{"file": "Choose a CSV or XLSX file"})
		return
	}
	if e != nil {
		httpx.Validation(w, map[string]string{"file": "Spreadsheet could not be parsed"})
		return
	}
	created, createdBatches := 0, 0
	for i, row := range records {
		if i == 0 || len(row) < 6 {
			continue
		}
		if row[0] == "batch" && len(row) >= 10 {
			if _, ok, _ := s.Plans.CanCreate(r.Context(), appauth.NurseryID(r), appsubscription.ResourceActiveBatches); !ok {
				continue
			}
			started, _ := strconv.Atoi(row[4])
			current, _ := strconv.Atoi(row[5])
			yield, _ := strconv.ParseFloat(row[6], 64)
			if started > 0 && current >= 0 && yield > 0 && yield <= 1 {
				tag, err := s.DB.Exec(r.Context(), `INSERT INTO production_batches(nursery_id,plant_id,started_quantity,current_quantity,expected_yield,started_at,expected_ready_at,status) SELECT $1,p.id,$5,$6,$7,$8,$9,$10 FROM plants p WHERE p.nursery_id=$1 AND p.name=$2 AND p.variety=$3 AND p.container_size=$4`, appauth.NurseryID(r), row[1], row[2], row[3], started, current, yield, row[7], row[8], row[9])
				if err == nil && tag.RowsAffected() > 0 {
					createdBatches++
				}
			}
			continue
		}
		if row[0] != "plant" {
			continue
		}
		if _, ok, _ := s.Plans.CanCreate(r.Context(), appauth.NurseryID(r), appsubscription.ResourcePlants); !ok {
			continue
		}
		days, _ := strconv.Atoi(row[4])
		space, _ := strconv.ParseFloat(row[5], 64)
		if days < 1 || space <= 0 {
			continue
		}
		_, e = s.DB.Exec(r.Context(), `INSERT INTO plants(nursery_id,name,variety,container_size,default_grow_days,space_units) VALUES($1,$2,$3,$4,$5,$6)`, appauth.NurseryID(r), row[1], row[2], row[3], days, space)
		if e == nil {
			created++
		}
	}
	httpx.WriteJSON(w, 200, map[string]any{"created_plants": created, "created_batches": createdBatches})
}

type xlsxCell struct {
	Type   string `xml:"t,attr"`
	Value  string `xml:"v"`
	Inline struct {
		Text string `xml:"t"`
	} `xml:"is"`
}

type xlsxRow struct {
	Cells []xlsxCell `xml:"c"`
}

type xlsxSheet struct {
	Rows []xlsxRow `xml:"sheetData>row"`
}

type sharedStrings struct {
	Values []struct {
		Text string `xml:"t"`
		Runs []struct {
			Text string `xml:"t"`
		} `xml:"r"`
	} `xml:"si"`
}

func readXLSX(r io.Reader) ([][]string, error) {
	data, e := io.ReadAll(r)
	if e != nil {
		return nil, e
	}
	z, e := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if e != nil {
		return nil, e
	}
	var sheet xlsxSheet
	shared := []string{}
	for _, f := range z.File {
		if f.Name == "xl/sharedStrings.xml" {
			rc, _ := f.Open()
			var ss sharedStrings
			e = xml.NewDecoder(rc).Decode(&ss)
			rc.Close()
			if e != nil {
				return nil, e
			}
			for _, v := range ss.Values {
				t := v.Text
				for _, run := range v.Runs {
					t += run.Text
				}
				shared = append(shared, t)
			}
		}
	}
	for _, f := range z.File {
		if f.Name == "xl/worksheets/sheet1.xml" {
			rc, _ := f.Open()
			e = xml.NewDecoder(rc).Decode(&sheet)
			rc.Close()
			if e != nil {
				return nil, e
			}
			break
		}
	}
	out := make([][]string, 0, len(sheet.Rows))
	for _, row := range sheet.Rows {
		values := make([]string, len(row.Cells))
		for i, c := range row.Cells {
			switch c.Type {
			case "s":
				n, _ := strconv.Atoi(c.Value)
				if n >= 0 && n < len(shared) {
					values[i] = shared[n]
				}
			case "inlineStr":
				values[i] = c.Inline.Text
			default:
				values[i] = c.Value
			}
		}
		out = append(out, values)
	}
	return out, nil
}
