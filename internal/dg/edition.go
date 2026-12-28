package dg

import (
	"fmt"
	"time"
)

// Mode is the transport mode a declaration is made for.
type Mode string

const (
	Air Mode = "air"
	Sea Mode = "sea"
)

// Edition is one edition of the IATA Dangerous Goods Regulations or one
// amendment of the IMDG Code, with the days on which this tool will use it.
type Edition struct {
	ID        string `json:"id"`
	Mode      Mode   `json:"mode"`
	Name      string `json:"name"`
	From      string `json:"from"`      // first shipment day it may be used, inclusive
	To        string `json:"to"`        // last shipment day this tool uses it, inclusive
	Mandatory string `json:"mandatory"` // first day it is the required text
	Note      string `json:"note"`
	Source    string `json:"source"`
}

// Editions is the single table of editions. It is the only place a date of
// force is written. It runs out on purpose: a shipment day past the last row
// is refused, not given the newest edition the tool happens to know.
//
// Sources: the Open MSME law check of 22 December 2026 (IMO IMDG Code page,
// IMO amendment-cycle PDF, DGM and Labelmaster summaries) and IATA's DGR 67
// addendum dated 1 January 2026.
var Editions = []Edition{
	{
		ID: "IATA-67", Mode: Air, Name: "IATA Dangerous Goods Regulations, 67th edition (2026)",
		From: "2026-01-01", To: "2026-12-31", Mandatory: "2026-01-01",
		Note:   "In force from 1 January 2026; replaced by the 68th edition on 1 January 2027.",
		Source: "https://www.iata.org/contentassets/90f8038b0eea42069554b2f4530f49ea/dgr-67-addendum-1---en---01-january-2026.pdf",
	},
	{
		ID: "IATA-68", Mode: Air, Name: "IATA Dangerous Goods Regulations, 68th edition (2027)",
		From: "2027-01-01", To: "2027-12-31", Mandatory: "2027-01-01",
		Note:   "Applies to air shipments from 1 January 2027. Adds new battery entries. The old lithium battery mark with a telephone number is phased out.",
		Source: "https://blog.labelmaster.com/iata-dgr-significant-changes-for-2027/",
	},
	{
		ID: "IMDG-42-24", Mode: Sea, Name: "IMDG Code, 2024 edition (Amendment 42-24)",
		From: "2026-01-01", To: "2027-12-31", Mandatory: "2026-01-01",
		Note:   "Mandatory from 1 January 2026 and stays in force through 31 December 2027.",
		Source: "https://www.imo.org/en/publications/pages/imdg%20code.aspx",
	},
	{
		ID: "IMDG-43-26", Mode: Sea, Name: "IMDG Code, 2026 edition (Amendment 43-26)",
		From: "2027-01-01", To: "2028-12-31", Mandatory: "2028-01-01",
		Note:   "May be used from 1 January 2027; mandatory from 1 January 2028. This tool's table stops at 31 December 2028.",
		Source: "https://www.dgmone.com/resources/dangerous-goods-regulation-changes-2027",
	},
}

// EditionByID finds an edition in the table.
func EditionByID(id string) (Edition, bool) {
	for _, e := range Editions {
		if e.ID == id {
			return e, true
		}
	}
	return Edition{}, false
}

// ParseDay reads a YYYY-MM-DD date.
func ParseDay(s string) (time.Time, error) {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return time.Time{}, fmt.Errorf("%q is not a date (YYYY-MM-DD)", s)
	}
	return t, nil
}

// EditionsFor lists every edition that may be used for a mode on a day.
func EditionsFor(mode Mode, day string) []Edition {
	var out []Edition
	for _, e := range Editions {
		if e.Mode == mode && e.From <= day && day <= e.To {
			out = append(out, e)
		}
	}
	return out
}

// EditionFor picks the edition for a shipment. When two may be used (sea in
// 2027), the mandatory one is the default and the other must be chosen on
// purpose. A day outside the table is an error, never a guess.
func EditionFor(mode Mode, day, choice string) (Edition, error) {
	if mode != Air && mode != Sea {
		return Edition{}, fmt.Errorf("transport mode %q is not air or sea", mode)
	}
	if _, err := ParseDay(day); err != nil {
		return Edition{}, err
	}
	options := EditionsFor(mode, day)
	if len(options) == 0 {
		return Edition{}, fmt.Errorf("this tool's edition table has no %s edition for a shipment on %s: check current rules and update the table in internal/dg/edition.go", mode, day)
	}
	if choice != "" {
		for _, e := range options {
			if e.ID == choice {
				return e, nil
			}
		}
		return Edition{}, fmt.Errorf("edition %s may not be used for a %s shipment on %s", choice, mode, day)
	}
	for _, e := range options {
		if e.Mandatory <= day {
			return e, nil
		}
	}
	return options[0], nil
}
