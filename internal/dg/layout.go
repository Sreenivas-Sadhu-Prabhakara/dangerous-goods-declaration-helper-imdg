package dg

import (
	"fmt"
	"strings"
)

// This file is the ONLY place the declaration's layout is defined.
//
// It is this tool's own working layout. It follows the content the IATA
// acceptance checklist (63rd edition, 2022) asks for on a Shipper's Declaration
// for Dangerous Goods and the sea transport-document content summarised by
// Maersk from IMDG chapter 5.4, but it is NOT the prescribed IATA form or the
// IMO multimodal dangerous goods form. The user copies it onto the current
// prescribed form and signs the certification statement there.

// LayoutTitle heads every printed declaration.
const LayoutTitle = "Dangerous goods declaration: working copy (this tool's own layout, not the prescribed form)"

// Field is one labelled value on the declaration.
type Field struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// DeclLine is one line of goods as printed.
type DeclLine struct {
	Fields []Field `json:"fields"`
	Marks  []Mark  `json:"marks"`
}

// Declaration is the printable working copy.
type Declaration struct {
	Title    string     `json:"title"`
	Stamp    string     `json:"stamp"` // "DRAFT" or "ISSUED No. n"
	Header   []Field    `json:"header"`
	Lines    []DeclLine `json:"lines"`
	Footer   []Field    `json:"footer"`
	Notices  []string   `json:"notices"`
	Problems []string   `json:"problems"`
}

// Layout builds the working copy of a declaration from a shipment and its
// assessment. stamp is "DRAFT" unless the declaration has been issued.
func Layout(s Shipment, r Result, stamp string) Declaration {
	d := Declaration{Title: LayoutTitle, Stamp: stamp, Notices: r.Notices, Problems: r.Problems, Lines: []DeclLine{}}
	edition := "none: see problems"
	if r.Edition != nil {
		edition = r.Edition.Name
	}
	if s.Mode == Air {
		d.Header = []Field{
			{"Transport mode", "Air"},
			{"Regulations used", edition},
			{"Shipper (name and address)", s.Shipper},
			{"Consignee (name and address)", s.Consignee},
			{"Air waybill number", s.Reference},
			{"Airport of departure", s.From},
			{"Airport of destination", s.To},
			{"Aircraft type", r.AircraftType},
			{"Shipment type", "Non-radioactive"},
			{"Date of shipment", s.Date},
		}
	} else {
		d.Header = []Field{
			{"Transport mode", "Sea"},
			{"Regulations used", edition},
			{"Shipper (name and address)", s.Shipper},
			{"Consignee (name and address)", s.Consignee},
			{"Booking or reference number", s.Reference},
			{"Port of loading", s.From},
			{"Port of discharge", s.To},
			{"Date of shipment", s.Date},
		}
	}
	for _, lr := range r.Lines {
		line := DeclLine{Marks: lr.Marks}
		desc := lr.Description
		if desc == "" {
			desc = lr.UN + ": " + lr.Verdict
		}
		line.Fields = append(line.Fields, Field{"Dangerous goods description", desc})
		if s.Mode == Sea && lr.Entry != nil && lr.Entry.Sea.MarinePollutant {
			line.Fields = append(line.Fields, Field{"Marine pollutant", "MARINE POLLUTANT"})
		}
		if s.Mode == Sea && lr.Entry != nil && isClass3(*lr.Entry) {
			line.Fields = append(line.Fields, Field{"Minimum flashpoint", strings.TrimSpace(lr.Line.Flashpoint) + " °C c.c."})
		}
		qty := "see problems"
		if lr.PerPackage > 0 {
			qty = fmt.Sprintf("%d %s x %s %s", lr.Line.Packages, lr.Line.PackagingType, lr.PerPackage, lr.Unit)
		}
		line.Fields = append(line.Fields, Field{"Quantity and type of packing", qty})
		if lr.Total > 0 {
			line.Fields = append(line.Fields, Field{"Total quantity", lr.Total.String() + " " + lr.Unit})
		}
		if s.Mode == Air {
			line.Fields = append(line.Fields, Field{"Packing instruction", lr.PI})
		}
		if s.Mode == Sea && lr.Entry != nil && lr.Entry.Sea.EmS != "" {
			line.Fields = append(line.Fields, Field{"EmS", lr.Entry.Sea.EmS})
		}
		line.Fields = append(line.Fields, Field{"Acceptability", lr.Verdict})
		d.Lines = append(d.Lines, line)
	}
	d.Footer = []Field{
		{"24-hour emergency telephone", s.EmergencyPhone},
		{"Name of signatory", s.Signatory},
		{"Place", s.Place},
		{"Certification statement", "Sign the certification statement on the current prescribed form. This working copy does not reproduce it."},
	}
	return d
}

// Text renders the declaration as plain text for download.
func (d Declaration) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n[%s]\n\n", d.Title, d.Stamp)
	for _, f := range d.Header {
		fmt.Fprintf(&b, "%s: %s\n", f.Label, f.Value)
	}
	for i, l := range d.Lines {
		fmt.Fprintf(&b, "\nLine %d\n", i+1)
		for _, f := range l.Fields {
			fmt.Fprintf(&b, "  %s: %s\n", f.Label, f.Value)
		}
		if len(l.Marks) > 0 {
			b.WriteString("  Marks and labels on each package:\n")
			for _, m := range l.Marks {
				fmt.Fprintf(&b, "    - %s  [%s]\n", m.Name, m.Basis)
			}
		}
	}
	b.WriteString("\n")
	for _, f := range d.Footer {
		fmt.Fprintf(&b, "%s: %s\n", f.Label, f.Value)
	}
	if len(d.Problems) > 0 {
		b.WriteString("\nNOT READY TO ISSUE:\n")
		for _, p := range d.Problems {
			fmt.Fprintf(&b, "  - %s\n", p)
		}
	}
	b.WriteString("\nNotes:\n")
	for _, n := range d.Notices {
		fmt.Fprintf(&b, "  - %s\n", n)
	}
	return b.String()
}
