package dg

import (
	"fmt"
	"slices"
	"strings"
)

// Classes this tool handles. Class 1 (explosives) and class 7 (radioactive
// material) need declarations and checks this tool does not make, so they are
// refused rather than half-handled.
var Classes = []string{"2.1", "2.2", "2.3", "3", "4.1", "4.2", "4.3", "5.1", "5.2", "6.1", "6.2", "8", "9"}

// Units a quantity or a per-package limit can be in. "kg G" is gross mass.
var Units = []string{"L", "kg", "kg G"}

// Limit kinds for one aircraft type.
const (
	LimitUnset     = ""          // not entered: the tool has no data
	LimitForbidden = "forbidden" // the entry is forbidden on this aircraft type
	LimitMax       = "max"       // a maximum net (or gross) quantity per package
	LimitNone      = "nolimit"   // the list says "no limit"
)

// Limit is the per-package quantity limit for one aircraft type, copied by the
// operator from their own copy of the IATA list.
type Limit struct {
	Kind string `json:"kind"`
	Max  Milli  `json:"max"`  // thousandths of Unit, when Kind is "max"
	Unit string `json:"unit"` // "L", "kg" or "kg G"
	PI   string `json:"pi"`   // packing instruction
}

// AirData is the operator's air figures for an entry and the IATA edition
// they checked them against. An empty Edition means no air data.
type AirData struct {
	Edition string `json:"edition"`
	PAX     Limit  `json:"pax"`     // passenger and cargo aircraft
	CAO     Limit  `json:"cao"`     // cargo aircraft only
	EHSMark bool   `json:"ehsMark"` // the entry needs the environmentally hazardous substance mark by air
}

// Sea statuses.
const (
	SeaUnset     = ""
	SeaForbidden = "forbidden"
	SeaPermitted = "permitted"
)

// SeaData is the operator's sea figures for an entry and the IMDG amendment
// they checked them against. An empty Edition means no sea data.
type SeaData struct {
	Edition         string `json:"edition"`
	Status          string `json:"status"`
	EmS             string `json:"ems"`
	MarinePollutant bool   `json:"marinePollutant"`
}

// Entry is one row of the operator's dangerous goods list. The tool ships
// with no rows: every figure here is typed or imported by the operator from a
// copy of the regulations they hold, and carries the source they name.
type Entry struct {
	ID           string   `json:"id"`
	UN           string   `json:"un"`
	PSN          string   `json:"psn"` // proper shipping name
	Class        string   `json:"class"`
	Subsidiary   []string `json:"subsidiary"`
	PG           string   `json:"pg"`           // "", "I", "II" or "III"
	PrimaryLabel string   `json:"primaryLabel"` // optional, e.g. "Class 9 lithium battery label"
	Source       string   `json:"source"`
	Air          AirData  `json:"air"`
	Sea          SeaData  `json:"sea"`
}

// Normalise tidies an entry the way it is stored: UN number in one form, names
// trimmed, subsidiaries in list order.
func (e *Entry) Normalise() {
	if un, err := ParseUN(e.UN); err == nil {
		e.UN = un
	}
	e.PSN = strings.Join(strings.Fields(e.PSN), " ")
	e.Class = strings.TrimSpace(e.Class)
	e.PG = strings.ToUpper(strings.TrimSpace(e.PG))
	e.PrimaryLabel = strings.TrimSpace(e.PrimaryLabel)
	e.Source = strings.TrimSpace(e.Source)
	e.Sea.EmS = strings.TrimSpace(e.Sea.EmS)
	e.Air.PAX.PI = strings.TrimSpace(e.Air.PAX.PI)
	e.Air.CAO.PI = strings.TrimSpace(e.Air.CAO.PI)
	var subs []string
	for _, s := range e.Subsidiary {
		if s = strings.TrimSpace(s); s != "" {
			subs = append(subs, s)
		}
	}
	slices.SortFunc(subs, func(a, b string) int { return slices.Index(Classes, a) - slices.Index(Classes, b) })
	e.Subsidiary = subs
}

// Validate refuses an entry that cannot be used safely. Every problem is
// listed, so the operator can fix them all at once.
func (e Entry) Validate() []string {
	var bad []string
	if _, err := ParseUN(e.UN); err != nil {
		bad = append(bad, err.Error())
	}
	if e.PSN == "" {
		bad = append(bad, "the proper shipping name is empty")
	}
	if !slices.Contains(Classes, e.Class) {
		bad = append(bad, fmt.Sprintf("class %q is not one this tool handles (%s); classes 1 and 7 are out of scope", e.Class, strings.Join(Classes, ", ")))
	}
	for _, s := range e.Subsidiary {
		if !slices.Contains(Classes, s) {
			bad = append(bad, fmt.Sprintf("subsidiary hazard %q is not one this tool handles", s))
		} else if s == e.Class {
			bad = append(bad, fmt.Sprintf("subsidiary hazard %s repeats the primary class", s))
		}
	}
	if len(slices.Compact(slices.Clone(e.Subsidiary))) != len(e.Subsidiary) {
		bad = append(bad, "a subsidiary hazard is listed twice")
	}
	if !slices.Contains([]string{"", "I", "II", "III"}, e.PG) {
		bad = append(bad, fmt.Sprintf("packing group %q is not I, II, III or blank", e.PG))
	}
	if e.Source == "" {
		bad = append(bad, "say where these figures come from (document, edition, page): an entry without a source is not accepted")
	}
	if e.Air.Edition != "" {
		if ed, ok := EditionByID(e.Air.Edition); !ok || ed.Mode != Air {
			bad = append(bad, fmt.Sprintf("air edition %q is not an IATA edition in this tool's table", e.Air.Edition))
		}
		bad = append(bad, checkLimit("passenger aircraft", e.Air.PAX)...)
		bad = append(bad, checkLimit("cargo aircraft only", e.Air.CAO)...)
	} else if e.Air.PAX.Kind != LimitUnset || e.Air.CAO.Kind != LimitUnset {
		bad = append(bad, "air figures are entered but no IATA edition is named: say which edition you checked them against")
	}
	if e.Sea.Edition != "" {
		if ed, ok := EditionByID(e.Sea.Edition); !ok || ed.Mode != Sea {
			bad = append(bad, fmt.Sprintf("sea edition %q is not an IMDG amendment in this tool's table", e.Sea.Edition))
		}
		if e.Sea.Status != SeaPermitted && e.Sea.Status != SeaForbidden {
			bad = append(bad, "say whether the IMDG Code permits this entry by sea or forbids it")
		}
		if strings.HasPrefix(e.UN, "ID") {
			bad = append(bad, "ID numbers exist only in the IATA list; an ID entry cannot have sea figures")
		}
	} else if e.Sea.Status != SeaUnset {
		bad = append(bad, "a sea status is entered but no IMDG amendment is named: say which amendment you checked it against")
	}
	return bad
}

func checkLimit(what string, l Limit) []string {
	switch l.Kind {
	case LimitForbidden:
		return nil
	case LimitNone:
		if l.PI == "" {
			return []string{what + ": give the packing instruction"}
		}
		return nil
	case LimitMax:
		var bad []string
		if l.Max <= 0 {
			bad = append(bad, what+": the maximum quantity per package must be more than zero")
		}
		if !slices.Contains(Units, l.Unit) {
			bad = append(bad, fmt.Sprintf("%s: unit %q is not L, kg or kg G", what, l.Unit))
		}
		if l.PI == "" {
			bad = append(bad, what+": give the packing instruction")
		}
		return bad
	case LimitUnset:
		return []string{what + ": say whether it is forbidden, has a maximum per package, or has no limit"}
	default:
		return []string{fmt.Sprintf("%s: limit kind %q is not known", what, l.Kind)}
	}
}

// sameIdentity is true when two entries are the same row of the list typed
// twice: same UN number, same proper shipping name ignoring case, spaces and
// punctuation, same packing group.
func sameIdentity(a, b Entry) bool {
	return a.UN == b.UN && fold(a.PSN) == fold(b.PSN) && a.PG == b.PG
}

// Dataset is the operator's dangerous goods list.
type Dataset []Entry

// Lookup returns every entry for a UN number. More than one is normal: the
// same UN number can carry several packing groups or proper shipping names.
func (d Dataset) Lookup(un string) []Entry {
	var out []Entry
	for _, e := range d {
		if e.UN == un {
			out = append(out, e)
		}
	}
	return out
}

// ByID finds an entry.
func (d Dataset) ByID(id string) (Entry, bool) {
	for _, e := range d {
		if e.ID == id {
			return e, true
		}
	}
	return Entry{}, false
}

// Conflict names an existing entry (other than the one being replaced) that
// has the same identity as e.
func (d Dataset) Conflict(e Entry) (Entry, bool) {
	for _, x := range d {
		if x.ID != e.ID && sameIdentity(x, e) {
			return x, true
		}
	}
	return Entry{}, false
}

// Description is the dangerous goods description in the order both the IATA
// declaration and the IMDG transport document use: UN number, proper shipping
// name (technical name in brackets), class, subsidiary hazards in brackets,
// packing group. By sea the packing group is preceded by "PG".
func (e Entry) Description(mode Mode, technical string) string {
	parts := []string{e.UN}
	name := e.PSN
	if t := strings.TrimSpace(technical); t != "" {
		name += " (" + t + ")"
	}
	parts = append(parts, name)
	class := e.Class
	if len(e.Subsidiary) > 0 {
		class += " (" + strings.Join(e.Subsidiary, ", ") + ")"
	}
	parts = append(parts, class)
	if e.PG != "" {
		if mode == Sea {
			parts = append(parts, "PG "+e.PG)
		} else {
			parts = append(parts, e.PG)
		}
	}
	return strings.Join(parts, ", ")
}
