package dg

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
)

// Shipment is what the shipper types for one declaration.
type Shipment struct {
	Mode           Mode   `json:"mode"`
	Date           string `json:"date"`    // the day the goods are handed to the carrier
	Edition        string `json:"edition"` // optional choice when two editions may be used
	Shipper        string `json:"shipper"`
	Consignee      string `json:"consignee"`
	Reference      string `json:"reference"` // air waybill or booking number
	From           string `json:"from"`      // airport or port of departure / loading
	To             string `json:"to"`        // airport or port of destination / discharge
	EmergencyPhone string `json:"emergencyPhone"`
	Signatory      string `json:"signatory"`
	Place          string `json:"place"`
	Lines          []Line `json:"lines"`
}

// Line is one kind of dangerous goods in the consignment: identical packages
// of one entry.
type Line struct {
	UN            string `json:"un"`
	EntryID       string `json:"entryId"`   // which entry, when the UN number has several
	Technical     string `json:"technical"` // technical name, printed in brackets after the PSN
	Packages      int    `json:"packages"`
	PackagingType string `json:"packagingType"` // e.g. "Fibreboard box"
	PerPackage    string `json:"perPackage"`    // as typed
	Unit          string `json:"unit"`
	Flashpoint    string `json:"flashpoint"`  // °C closed cup, by sea for class 3
	LithiumMark   bool   `json:"lithiumMark"` // the shipper has decided the lithium battery mark applies
	Orientation   bool   `json:"orientation"` // combination packaging with liquids in inner packagings
}

// Mark is one mark or label the packages need, with the rule it comes from.
type Mark struct {
	Name  string `json:"name"`
	Basis string `json:"basis"`
}

// Line statuses.
const (
	StatusNotInData   = "not_in_data"
	StatusChoose      = "choose"
	StatusInvalid     = "invalid"
	StatusNotAccepted = "not_accepted"
	StatusAccepted    = "accepted"
	StatusCAOOnly     = "cao_only"
)

// LineResult is the verdict for one line, with the reason it came from.
type LineResult struct {
	Index       int      `json:"index"`
	UN          string   `json:"un"`
	Status      string   `json:"status"`
	Verdict     string   `json:"verdict"`
	Basis       string   `json:"basis"`
	Entry       *Entry   `json:"entry,omitempty"` // a snapshot of the entry used
	Options     []Entry  `json:"options,omitempty"`
	Description string   `json:"description"`
	PerPackage  Milli    `json:"perPackage"`
	Total       Milli    `json:"total"`
	Unit        string   `json:"unit"`
	PI          string   `json:"pi"`
	Marks       []Mark   `json:"marks"`
	Problems    []string `json:"problems"`
	Line        Line     `json:"line"`
}

// Result is the whole assessment. A result with any problem is a DRAFT and
// cannot be issued.
type Result struct {
	Mode         Mode         `json:"mode"`
	Date         string       `json:"date"`
	Edition      *Edition     `json:"edition,omitempty"`
	OtherEdition []Edition    `json:"otherEditions"`
	AircraftType string       `json:"aircraftType"`
	Lines        []LineResult `json:"lines"`
	Problems     []string     `json:"problems"`
	Notices      []string     `json:"notices"`
	Draft        bool         `json:"draft"`
}

const (
	airMarkBasis = "IATA dangerous goods acceptance checklist, 63rd edition (2022), item "
	seaMarkBasis = "IMDG Code marking and labelling: not read for this tool, check current rules"
)

// NationalNotice is printed on every result: the law check found no settled
// answer on Indian and Philippine national licences and training.
const NationalNotice = "Indian and Philippine national dangerous goods licences, approvals and training rules are not checked by this tool: check current rules with your carrier and the national authority."

// Assess classifies every line, decides acceptability by the shipment's mode,
// works out marks and labels, and lists every reason the declaration cannot
// be issued yet. today is the local date the assessment is made.
func Assess(d Dataset, s Shipment, today string) Result {
	r := Result{Mode: s.Mode, Date: s.Date, Lines: []LineResult{}, Problems: []string{}, OtherEdition: []Edition{}}
	r.Notices = []string{
		NationalNotice,
		"Operator and State variations, carrier acceptance and the packaging's UN specification marks are not checked.",
		"This is this tool's own working layout, not the prescribed IATA or IMO form. Transfer it to the current prescribed form and sign the certification statement there.",
	}
	edition, err := EditionFor(s.Mode, s.Date, s.Edition)
	if err != nil {
		r.Problems = append(r.Problems, err.Error())
	} else {
		r.Edition = &edition
		for _, e := range EditionsFor(s.Mode, s.Date) {
			if e.ID != edition.ID {
				r.OtherEdition = append(r.OtherEdition, e)
			}
		}
		if s.Date < today {
			r.Problems = append(r.Problems, fmt.Sprintf("the shipment date %s is before today (%s): a declaration is made for goods about to be handed over, not back-dated", s.Date, today))
		}
	}
	for field, value := range map[string]string{"shipper's name and address": s.Shipper, "consignee's name and address": s.Consignee, "name of the person signing": s.Signatory} {
		if strings.TrimSpace(value) == "" {
			r.Problems = append(r.Problems, "the "+field+" is empty")
		}
	}
	if len(s.Lines) == 0 {
		r.Problems = append(r.Problems, "add at least one line of dangerous goods")
	}
	slices.Sort(r.Problems)

	totalPackages := 0
	cao := false
	for i, line := range s.Lines {
		lr := assessLine(d, s.Mode, r.Edition, line)
		lr.Index = i + 1
		totalPackages += line.Packages
		if lr.Status == StatusCAOOnly {
			cao = true
		}
		r.Lines = append(r.Lines, lr)
	}
	if s.Mode == Air && totalPackages > 1 {
		for i := range r.Lines {
			if r.Lines[i].Entry != nil {
				r.Lines[i].Marks = append(r.Lines[i].Marks, Mark{"Net quantity (or gross mass followed by G) on each package, unless the contents of every package are identical", airMarkBasis + "35, DGR 7.1.4.1(c)"})
			}
		}
	}
	if s.Mode == Air {
		r.AircraftType = "Passenger and Cargo Aircraft"
		if cao {
			r.AircraftType = "Cargo Aircraft Only"
		}
	}
	for _, lr := range r.Lines {
		for _, p := range lr.Problems {
			r.Problems = append(r.Problems, fmt.Sprintf("line %d (%s): %s", lr.Index, lr.UN, p))
		}
	}
	r.Draft = len(r.Problems) > 0
	return r
}

func assessLine(d Dataset, mode Mode, edition *Edition, line Line) LineResult {
	lr := LineResult{UN: strings.TrimSpace(line.UN), Line: line, Marks: []Mark{}, Problems: []string{}}
	un, err := ParseUN(line.UN)
	if err != nil {
		lr.Status, lr.Verdict = StatusInvalid, err.Error()
		lr.Problems = append(lr.Problems, err.Error())
		return lr
	}
	lr.UN = un
	matches := d.Lookup(un)
	switch {
	case len(matches) == 0:
		lr.Status = StatusNotInData
		lr.Verdict = un + " is not in this tool's data. That does not mean it is not dangerous goods: add the entry from your copy of the regulations."
		lr.Problems = append(lr.Problems, un+" is not in this tool's data")
		return lr
	case line.EntryID != "":
		i := slices.IndexFunc(matches, func(e Entry) bool { return e.ID == line.EntryID })
		if i < 0 {
			lr.Status, lr.Options = StatusChoose, matches
			lr.Verdict = "the entry chosen for this line is not a " + un + " entry any more: choose again"
			lr.Problems = append(lr.Problems, lr.Verdict)
			return lr
		}
		matches = matches[i : i+1]
	case len(matches) > 1:
		lr.Status, lr.Options = StatusChoose, matches
		lr.Verdict = fmt.Sprintf("%s has %d entries in your list (different packing groups or names): choose the one that fits the goods", un, len(matches))
		lr.Problems = append(lr.Problems, "choose which "+un+" entry applies")
		return lr
	}
	e := matches[0]
	lr.Entry = &e
	lr.Description = e.Description(mode, line.Technical)

	// Quantity.
	if line.Packages < 1 {
		lr.Problems = append(lr.Problems, "the number of packages must be at least 1")
	}
	if strings.TrimSpace(line.PackagingType) == "" {
		lr.Problems = append(lr.Problems, "say what type of packaging is used")
	}
	if !slices.Contains(Units, line.Unit) {
		lr.Problems = append(lr.Problems, fmt.Sprintf("unit %q is not L, kg or kg G", line.Unit))
	}
	q, qerr := ParseQuantity(line.PerPackage)
	if qerr != nil {
		lr.Problems = append(lr.Problems, "quantity per package: "+qerr.Error())
	} else if q == 0 {
		lr.Problems = append(lr.Problems, "quantity per package is zero")
	} else {
		lr.PerPackage, lr.Unit = q, line.Unit
		if line.Packages > 0 && int64(line.Packages) > math.MaxInt64/int64(q) {
			lr.Problems = append(lr.Problems, "the total quantity is too large to add up: check the number of packages and the quantity per package")
		} else if line.Packages > 0 {
			lr.Total = q * Milli(line.Packages)
		}
	}

	if edition == nil {
		lr.Status, lr.Verdict = StatusInvalid, "no edition could be chosen for this shipment, so acceptability was not judged"
		return lr
	}
	switch mode {
	case Air:
		airLine(&lr, e, *edition, line, qerr == nil && q > 0)
	case Sea:
		seaLine(&lr, e, *edition, line)
	}
	return lr
}

func airLine(lr *LineResult, e Entry, edition Edition, line Line, haveQty bool) {
	if e.Air.Edition == "" {
		lr.Status = StatusNotInData
		lr.Verdict = "your entry has no air figures: air acceptability is not in this tool's data"
		lr.Problems = append(lr.Problems, "the entry has no air figures")
		return
	}
	if e.Air.Edition != edition.ID {
		lr.Status = StatusNotInData
		lr.Verdict = fmt.Sprintf("your entry's air figures were checked against %s, but this shipment needs %s", e.Air.Edition, edition.ID)
		lr.Problems = append(lr.Problems, lr.Verdict+": check the entry against "+edition.ID+" and update it")
		return
	}
	basis := fmt.Sprintf("your entry, checked against %s (source: %s)", edition.Name, e.Source)
	lr.Basis = basis
	if e.Air.PAX.Kind == LimitForbidden && e.Air.CAO.Kind == LimitForbidden {
		lr.Status, lr.Verdict = StatusNotAccepted, "forbidden by air on both passenger and cargo aircraft"
		lr.Problems = append(lr.Problems, lr.Verdict)
		return
	}
	if !haveQty || !slices.Contains(Units, line.Unit) {
		lr.Status, lr.Verdict = StatusInvalid, "acceptability needs a valid quantity and unit per package"
		return
	}
	// A limit in another unit cannot be compared. Judge nothing rather than call it "over the limit" or
	// Cargo Aircraft Only: an aerosol typed in L against limits in kg is not a package that is too big.
	for _, l := range []Limit{e.Air.PAX, e.Air.CAO} {
		if l.Kind == LimitMax && l.Unit != line.Unit {
			lr.Status = StatusInvalid
			lr.Verdict = fmt.Sprintf("your entry's limit is in %s but the quantity is in %s, so it cannot be compared: give the quantity per package in %s", l.Unit, line.Unit, l.Unit)
			lr.Problems = append(lr.Problems, lr.Verdict)
			return
		}
	}
	pax, paxWhy := fits(e.Air.PAX, lr.PerPackage, line.Unit)
	caoOK, caoWhy := fits(e.Air.CAO, lr.PerPackage, line.Unit)
	switch {
	case pax && caoOK:
		lr.Status, lr.PI = StatusAccepted, e.Air.PAX.PI
		lr.Verdict = "accepted on passenger and cargo aircraft: " + paxWhy
	case caoOK:
		lr.Status, lr.PI = StatusCAOOnly, e.Air.CAO.PI
		lr.Verdict = "cargo aircraft only: passenger aircraft " + paxWhy + "; cargo aircraft " + caoWhy
	case pax:
		lr.Status = StatusNotAccepted
		lr.Verdict = "your entry allows passenger aircraft but not cargo aircraft, which the list does not do: check the entry"
		lr.Problems = append(lr.Problems, lr.Verdict)
		return
	default:
		lr.Status = StatusNotAccepted
		lr.Verdict = "not accepted by air in packages of this size: passenger aircraft " + paxWhy + "; cargo aircraft " + caoWhy + ". Use smaller packages."
		lr.Problems = append(lr.Problems, "the quantity per package is over every air limit in your entry")
		return
	}
	lr.Marks = append(lr.Marks,
		Mark{"UN number and proper shipping name: " + e.UN + " " + e.PSN + technicalSuffix(line.Technical), airMarkBasis + "32 and 33, DGR 7.1.4.1(a)"},
		Mark{"Full name and address of shipper and consignee", airMarkBasis + "34, DGR 7.1.4.1(b)"},
		Mark{primaryLabel(e), airMarkBasis + "42, DGR 7.2.3.1"})
	for _, s := range e.Subsidiary {
		lr.Marks = append(lr.Marks, Mark{"Subsidiary hazard label " + s, airMarkBasis + "43, DGR 7.2.3.1 and 7.2.6.2.3"})
	}
	if lr.Status == StatusCAOOnly {
		lr.Marks = append(lr.Marks, Mark{"Cargo Aircraft Only label, on the same surface as and near the hazard labels", airMarkBasis + "44, DGR 7.2.4.2 and 7.2.6.3"})
	}
	if e.Air.EHSMark {
		lr.Marks = append(lr.Marks, Mark{"Environmentally hazardous substance mark", airMarkBasis + "40, DGR 7.1.5.3 (your entry says it applies)"})
	}
	if line.LithiumMark {
		lr.Marks = append(lr.Marks, lithiumMark(airMarkBasis+"41, DGR 7.1.5.5"))
	}
	if line.Orientation {
		lr.Marks = append(lr.Marks, Mark{"Orientation labels (package orientation arrows) on two opposite sides", airMarkBasis + "45, DGR 7.2.4.4"})
	}
}

func seaLine(lr *LineResult, e Entry, edition Edition, line Line) {
	if strings.HasPrefix(e.UN, "ID") {
		lr.Status, lr.Verdict = StatusNotAccepted, e.UN+" is an IATA ID number; the IMDG Code uses UN numbers only"
		lr.Problems = append(lr.Problems, lr.Verdict)
		return
	}
	if e.Sea.Edition == "" {
		lr.Status = StatusNotInData
		lr.Verdict = "your entry has no sea figures: sea acceptability is not in this tool's data"
		lr.Problems = append(lr.Problems, "the entry has no sea figures")
		return
	}
	if e.Sea.Edition != edition.ID {
		lr.Status = StatusNotInData
		lr.Verdict = fmt.Sprintf("your entry's sea figures were checked against %s, but this shipment uses %s", e.Sea.Edition, edition.ID)
		lr.Problems = append(lr.Problems, lr.Verdict+": check the entry against "+edition.ID+" and update it")
		return
	}
	lr.Basis = fmt.Sprintf("your entry, checked against %s (source: %s)", edition.Name, e.Source)
	if e.Sea.Status == SeaForbidden {
		lr.Status, lr.Verdict = StatusNotAccepted, "forbidden by sea"
		lr.Problems = append(lr.Problems, lr.Verdict)
		return
	}
	lr.Status = StatusAccepted
	lr.Verdict = "permitted by sea. This tool does not check IMDG packing instructions, limited quantities, stowage or segregation."
	if isClass3(e) {
		if strings.TrimSpace(line.Flashpoint) == "" {
			lr.Problems = append(lr.Problems, "class 3 hazard: state the minimum flashpoint in °C closed cup")
		} else if !flashpointPattern.MatchString(strings.TrimSpace(line.Flashpoint)) { // ParseFloat took "NaN", "Inf" and "1e3"
			lr.Problems = append(lr.Problems, fmt.Sprintf("flashpoint %q is not a number of °C", line.Flashpoint))
		}
	}
	lr.Marks = append(lr.Marks,
		Mark{"UN number and proper shipping name: " + e.UN + " " + e.PSN + technicalSuffix(line.Technical), seaMarkBasis},
		Mark{primaryLabel(e), seaMarkBasis})
	for _, s := range e.Subsidiary {
		lr.Marks = append(lr.Marks, Mark{"Subsidiary hazard label " + s, seaMarkBasis})
	}
	if e.Sea.MarinePollutant {
		lr.Marks = append(lr.Marks, Mark{"Marine pollutant mark", seaMarkBasis + " (your entry says it is a marine pollutant)"})
	}
	if line.LithiumMark {
		lr.Marks = append(lr.Marks, lithiumMark(seaMarkBasis))
	}
	if line.Orientation {
		lr.Marks = append(lr.Marks, Mark{"Orientation arrows on two opposite sides", seaMarkBasis})
	}
}

// fits judges a per-package quantity against one aircraft type's limit. The
// limit itself is the allowed amount: a package exactly at the limit fits.
func fits(l Limit, q Milli, unit string) (bool, string) {
	switch l.Kind {
	case LimitForbidden:
		return false, "forbidden"
	case LimitNone:
		return true, "no limit per package (PI " + l.PI + ")"
	case LimitMax:
		if l.Unit != unit {
			return false, fmt.Sprintf("limit is in %s but the quantity is in %s, so it cannot be compared: give the quantity in %s", l.Unit, unit, l.Unit)
		}
		if q <= l.Max {
			return true, fmt.Sprintf("%s %s per package is within %s %s (PI %s)", q, unit, l.Max, l.Unit, l.PI)
		}
		return false, fmt.Sprintf("%s %s per package is over %s %s", q, unit, l.Max, l.Unit)
	}
	return false, "no figure in your entry"
}

var flashpointPattern = regexp.MustCompile(`^-?\d{1,3}(\.\d+)?$`)

func isClass3(e Entry) bool { return e.Class == "3" || slices.Contains(e.Subsidiary, "3") }

func technicalSuffix(t string) string {
	if t = strings.TrimSpace(t); t != "" {
		return " (" + t + ")"
	}
	return ""
}

func primaryLabel(e Entry) string {
	if e.PrimaryLabel != "" {
		return e.PrimaryLabel + " (from your entry)"
	}
	return "Hazard label " + e.Class
}

// lithiumMark is the battery mark without a telephone number: the version
// with a telephone number is phased out after 31 December 2026.
func lithiumMark(basis string) Mark {
	return Mark{"Lithium battery mark, current design with no telephone number (the old mark with a telephone number is not to be used after 31 December 2026)", basis}
}
