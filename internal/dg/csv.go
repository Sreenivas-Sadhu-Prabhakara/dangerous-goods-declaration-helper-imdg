package dg

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
)

// CSVHeader is the column order for importing and exporting the list.
var CSVHeader = []string{"un", "psn", "class", "subsidiary", "pg", "primary_label", "source",
	"air_edition", "pax_limit", "pax_unit", "pax_pi", "cao_limit", "cao_unit", "cao_pi", "air_ehs_mark",
	"sea_edition", "sea_status", "ems", "marine_pollutant"}

// ParseCSV reads a list in CSVHeader's columns. It is all or nothing: if any
// row is wrong, every wrong row is reported and nothing is returned, so a
// half-imported list cannot pass for a whole one.
func ParseCSV(r io.Reader) ([]Entry, error) {
	rd := csv.NewReader(r)
	rd.FieldsPerRecord = -1
	rows, err := rd.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("the file is not readable CSV: %w", err)
	}
	if len(rows) == 0 {
		return nil, errors.New("the file is empty")
	}
	head := rows[0]
	if len(head) > 0 {
		head[0] = strings.TrimPrefix(head[0], "\ufeff")
	}
	col := map[string]int{}
	for i, h := range head {
		col[strings.ToLower(strings.TrimSpace(h))] = i
	}
	for _, h := range CSVHeader {
		if _, ok := col[h]; !ok {
			return nil, fmt.Errorf("the header row has no %q column; expected: %s", h, strings.Join(CSVHeader, ","))
		}
	}
	var out []Entry
	var bad []string
	for n, row := range rows[1:] {
		get := func(h string) string {
			if i := col[h]; i < len(row) {
				return strings.TrimSpace(row[i])
			}
			return ""
		}
		if strings.Join(row, "") == "" {
			continue
		}
		e := Entry{UN: get("un"), PSN: get("psn"), Class: get("class"), PG: get("pg"), PrimaryLabel: get("primary_label"), Source: get("source")}
		if s := get("subsidiary"); s != "" {
			e.Subsidiary = strings.Split(s, ";")
		}
		var errs []string
		e.Air.Edition = get("air_edition")
		e.Air.PAX, errs = limitCell(get("pax_limit"), get("pax_unit"), get("pax_pi"), "pax_limit", errs)
		e.Air.CAO, errs = limitCell(get("cao_limit"), get("cao_unit"), get("cao_pi"), "cao_limit", errs)
		e.Air.EHSMark, errs = boolCell(get("air_ehs_mark"), "air_ehs_mark", errs)
		e.Sea = SeaData{Edition: get("sea_edition"), Status: strings.ToLower(get("sea_status")), EmS: get("ems")}
		e.Sea.MarinePollutant, errs = boolCell(get("marine_pollutant"), "marine_pollutant", errs)
		e.Normalise()
		errs = append(errs, e.Validate()...)
		for _, prev := range out {
			if sameIdentity(prev, e) {
				errs = append(errs, "the same UN number, name and packing group appears twice in the file")
			}
		}
		if len(errs) > 0 {
			bad = append(bad, fmt.Sprintf("row %d: %s", n+2, strings.Join(errs, "; ")))
			continue
		}
		out = append(out, e)
	}
	if len(bad) > 0 {
		return nil, errors.New(strings.Join(bad, "\n"))
	}
	if len(out) == 0 {
		return nil, errors.New("the file has a header but no rows")
	}
	return out, nil
}

func limitCell(v, unit, pi, name string, errs []string) (Limit, []string) {
	l := Limit{Unit: unit, PI: pi}
	switch strings.ToLower(v) {
	case "":
		l.Kind = LimitUnset
	case "forbidden":
		l.Kind = LimitForbidden
	case "no limit", "nolimit":
		l.Kind = LimitNone
	default:
		q, err := ParseQuantity(v)
		if err != nil {
			return l, append(errs, name+": "+err.Error())
		}
		l.Kind, l.Max = LimitMax, q
	}
	return l, errs
}

func boolCell(v, name string, errs []string) (bool, []string) {
	switch strings.ToLower(v) {
	case "", "no", "false", "n":
		return false, errs
	case "yes", "true", "y":
		return true, errs
	}
	return false, append(errs, fmt.Sprintf("%s: %q is not yes or no", name, v))
}

// WriteCSV writes the list in CSVHeader's columns, readable by ParseCSV.
func WriteCSV(d Dataset) []byte {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write(CSVHeader)
	cell := func(l Limit) string {
		switch l.Kind {
		case LimitForbidden:
			return "forbidden"
		case LimitNone:
			return "no limit"
		case LimitMax:
			return l.Max.String()
		}
		return ""
	}
	yn := func(b bool) string {
		if b {
			return "yes"
		}
		return "no"
	}
	for _, e := range d {
		_ = w.Write([]string{e.UN, e.PSN, e.Class, strings.Join(e.Subsidiary, ";"), e.PG, e.PrimaryLabel, e.Source,
			e.Air.Edition, cell(e.Air.PAX), e.Air.PAX.Unit, e.Air.PAX.PI, cell(e.Air.CAO), e.Air.CAO.Unit, e.Air.CAO.PI, yn(e.Air.EHSMark),
			e.Sea.Edition, e.Sea.Status, e.Sea.EmS, yn(e.Sea.MarinePollutant)})
	}
	w.Flush()
	return buf.Bytes()
}
