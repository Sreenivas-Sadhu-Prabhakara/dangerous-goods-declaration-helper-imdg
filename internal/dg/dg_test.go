package dg

import (
	"errors"
	"strings"
	"testing"
)

// The entries below are made up to exercise the engine. They are not copied
// from the IATA or IMDG lists and must not be read as real figures.
func paint(id, pg string) Entry {
	return Entry{ID: id, UN: "UN1263", PSN: "PAINT", Class: "3", PG: pg, Source: "test fixture",
		Air: AirData{Edition: "IATA-67",
			PAX: Limit{Kind: LimitMax, Max: 5000, Unit: "L", PI: "P1"},
			CAO: Limit{Kind: LimitMax, Max: 60000, Unit: "L", PI: "C1"}},
		Sea: SeaData{Edition: "IMDG-42-24", Status: SeaPermitted, EmS: "F-X, S-X"}}
}

func airShipment(lines ...Line) Shipment {
	return Shipment{Mode: Air, Date: "2026-12-30", Shipper: "S", Consignee: "C", Signatory: "N", Lines: lines}
}

func line(qty, unit string) Line {
	return Line{UN: "1263", Packages: 2, PackagingType: "Fibreboard box", PerPackage: qty, Unit: unit}
}

const today = "2026-12-29"

func TestParseQuantityCommas(t *testing.T) {
	good := map[string]Milli{"5": 5000, "2.5": 2500, "0.001": 1, "1,000": 1000000, "100,000": 100000000, "1,00,000": 100000000, "12,34,567.5": 1234567500}
	for in, want := range good {
		got, err := ParseQuantity(in)
		if err != nil || got != want {
			t.Errorf("ParseQuantity(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"1,5", "1,00,00", "80,50", "1.0005", "-1", "", "5 L", "1,000,00", "2,5"} {
		if _, err := ParseQuantity(in); err == nil {
			t.Errorf("ParseQuantity(%q) accepted; want refusal", in)
		}
	}
	if _, err := ParseQuantity("1,5"); err == nil || !strings.Contains(err.Error(), `"1,5"`) {
		t.Errorf("refusal must quote what was typed, got %v", err)
	}
}

func TestParseUN(t *testing.T) {
	for in, want := range map[string]string{"1263": "UN1263", "un 1263": "UN1263", "UN-1263": "UN1263", " UN1263 ": "UN1263", "id8000": "ID8000"} {
		if got, err := ParseUN(in); err != nil || got != want {
			t.Errorf("ParseUN(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"126", "12634", "UNX263", "", "UN 12 63 4"} {
		if _, err := ParseUN(in); err == nil {
			t.Errorf("ParseUN(%q) accepted", in)
		}
	}
}

// Mislead 1: a UN number missing from the list must never read as "not dangerous".
func TestNotInDataIsLoudAndBlocks(t *testing.T) {
	r := Assess(Dataset{paint("E1", "II")}, airShipment(Line{UN: "3480", Packages: 1, PackagingType: "box", PerPackage: "1", Unit: "kg"}), today)
	if !r.Draft || r.Lines[0].Status != StatusNotInData {
		t.Fatalf("want draft + not_in_data, got %+v", r.Lines[0])
	}
	if !strings.Contains(r.Lines[0].Verdict, "not in this tool's data") || !strings.Contains(r.Lines[0].Verdict, "does not mean it is not dangerous") {
		t.Errorf("verdict must say not in data, got %q", r.Lines[0].Verdict)
	}
	if r.Lines[0].Description != "" || len(r.Lines[0].Marks) != 0 {
		t.Error("no description or marks may be invented for a missing entry")
	}
	if r := Assess(Dataset{}, airShipment(Line{UN: "126"}), today); r.Lines[0].Status != StatusInvalid || !r.Draft {
		t.Error("a malformed UN number must be refused")
	}
}

// Mislead 2: several entries for one UN number must not silently pick the first.
func TestAmbiguousUNNeedsChoice(t *testing.T) {
	d := Dataset{paint("E1", "II"), paint("E2", "III")}
	r := Assess(d, airShipment(line("1", "L")), today)
	if r.Lines[0].Status != StatusChoose || len(r.Lines[0].Options) != 2 || !r.Draft {
		t.Fatalf("want choose with 2 options, got %+v", r.Lines[0])
	}
	l := line("1", "L")
	l.EntryID = "E2"
	r = Assess(d, airShipment(l), today)
	if r.Draft || r.Lines[0].Entry.ID != "E2" || r.Lines[0].Description != "UN1263, PAINT, 3, III" {
		t.Fatalf("chosen entry not used: %+v %v", r.Lines[0], r.Problems)
	}
	l.EntryID = "E9"
	if r := Assess(d, airShipment(l), today); r.Lines[0].Status != StatusChoose {
		t.Error("a stale entry choice must ask again")
	}
}

// Mislead 3: per-package limits judged exactly, boundary inclusive, units never mixed.
func TestAirLimits(t *testing.T) {
	d := Dataset{paint("E1", "II")}
	cases := []struct {
		qty, unit, status, aircraft string
		draft                       bool
	}{
		{"5", "L", StatusAccepted, "Passenger and Cargo Aircraft", false},
		{"5.001", "L", StatusCAOOnly, "Cargo Aircraft Only", false},
		{"60", "L", StatusCAOOnly, "Cargo Aircraft Only", false},
		{"60.001", "L", StatusNotAccepted, "Passenger and Cargo Aircraft", true},
		{"5", "kg", StatusInvalid, "Passenger and Cargo Aircraft", true},
	}
	for _, c := range cases {
		r := Assess(d, airShipment(line(c.qty, c.unit)), today)
		lr := r.Lines[0]
		if lr.Status != c.status || r.AircraftType != c.aircraft || r.Draft != c.draft {
			t.Errorf("%s %s: got %s / %s / draft %v (%s)", c.qty, c.unit, lr.Status, r.AircraftType, r.Draft, lr.Verdict)
		}
	}
	r := Assess(d, airShipment(line("5", "kg")), today)
	if !strings.Contains(r.Lines[0].Verdict, "cannot be compared") {
		t.Errorf("unit mismatch must be named, got %q", r.Lines[0].Verdict)
	}
	r = Assess(d, airShipment(line("6", "L")), today)
	if r.Lines[0].PI != "C1" || !hasMark(r.Lines[0], "Cargo Aircraft Only label") {
		t.Errorf("CAO line needs the CAO PI and label: %+v", r.Lines[0])
	}
	if r.Lines[0].Total != 12000 {
		t.Errorf("total = %v, want 12 L", r.Lines[0].Total)
	}
	r = Assess(d, airShipment(line("1,5", "L")), today)
	if !r.Draft || r.Lines[0].PerPackage != 0 {
		t.Error("a misplaced comma must not become 15 L")
	}
	forbidden := paint("E1", "II")
	forbidden.Air.PAX, forbidden.Air.CAO = Limit{Kind: LimitForbidden}, Limit{Kind: LimitForbidden}
	if r := Assess(Dataset{forbidden}, airShipment(line("0.1", "L")), today); r.Lines[0].Status != StatusNotAccepted || !r.Draft {
		t.Error("forbidden by air must block")
	}
	noLimit := paint("E1", "II")
	noLimit.Air.CAO = Limit{Kind: LimitNone, PI: "C9"}
	if r := Assess(Dataset{noLimit}, airShipment(line("500", "L")), today); r.Lines[0].Status != StatusCAOOnly || r.Lines[0].PI != "C9" {
		t.Errorf("no-limit CAO: %+v", r.Lines[0])
	}
}

// Mislead 4: the edition comes from mode and date, and an entry checked
// against another edition blocks the declaration.
func TestEditionByModeAndDate(t *testing.T) {
	for _, c := range []struct {
		mode      Mode
		day, want string
		choice    string
		wantErr   bool
	}{
		{Air, "2026-12-31", "IATA-67", "", false},
		{Air, "2027-01-01", "IATA-68", "", false},
		{Air, "2028-01-01", "", "", true},
		{Air, "2025-12-31", "", "", true},
		{Sea, "2026-06-01", "IMDG-42-24", "", false},
		{Sea, "2027-06-01", "IMDG-42-24", "", false},
		{Sea, "2027-06-01", "IMDG-43-26", "IMDG-43-26", false},
		{Sea, "2026-06-01", "", "IMDG-43-26", true},
		{Sea, "2028-01-01", "IMDG-43-26", "", false},
		{Sea, "2028-01-01", "", "IMDG-42-24", true},
		{Sea, "2029-01-01", "", "", true},
		{"road", "2027-01-01", "", "", true},
	} {
		e, err := EditionFor(c.mode, c.day, c.choice)
		if (err != nil) != c.wantErr || (!c.wantErr && e.ID != c.want) {
			t.Errorf("EditionFor(%s, %s, %q) = %s, %v", c.mode, c.day, c.choice, e.ID, err)
		}
	}
	s := airShipment(line("1", "L"))
	s.Date = "2027-01-04"
	r := Assess(Dataset{paint("E1", "II")}, s, today)
	if !r.Draft || r.Lines[0].Status != StatusNotInData || !strings.Contains(r.Lines[0].Verdict, "IATA-68") {
		t.Errorf("entry checked against 67th must block a 2027 air shipment: %+v", r.Lines[0])
	}
	if r.Edition == nil || r.Edition.ID != "IATA-68" {
		t.Error("the 2027 air edition must be the 68th")
	}
}

// Mislead 5: nothing can be issued while anything is unresolved, and back-dating is refused.
func TestIssueRefusesDraftAndBackdating(t *testing.T) {
	st := New()
	if _, _, err := st.PutEntry(paint("", "II"), false); err != nil {
		t.Fatal(err)
	}
	s := airShipment(line("1", "L"))
	s.Shipper = ""
	if _, err := st.Issue(s, today, "t", 0, ""); err == nil {
		t.Error("issued without a shipper")
	}
	s = airShipment(line("1", "L"))
	s.Date = "2026-12-28"
	if _, err := st.Issue(s, today, "t", 0, ""); err == nil || !strings.Contains(err.Error(), "before today") {
		t.Errorf("back-dated declaration issued: %v", err)
	}
	s.Date = today
	d, err := st.Issue(s, today, "t", 0, "")
	if err != nil || d.No != 1 || d.Result.Draft {
		t.Fatalf("issue failed: %v", err)
	}
	if len(st.Issued) != 1 {
		t.Fatal("not appended")
	}
}

// Mislead 6: a correction to the list never rewrites what was issued, and the
// operator is told which issued declarations used the old figures.
func TestCorrectionNamesIssuedAndKeepsSnapshot(t *testing.T) {
	st := New()
	e, _, _ := st.PutEntry(paint("", "II"), false)
	s := airShipment(line("5", "L"))
	if _, err := st.Issue(s, today, "t", 0, ""); err != nil {
		t.Fatal(err)
	}
	fixed := e
	fixed.Air.PAX.Max = 1000
	if _, affected, err := st.PutEntry(fixed, false); !errors.Is(err, ErrNeedsConfirm) || len(affected) != 1 || affected[0] != 1 {
		t.Fatalf("want needs-confirm naming no. 1, got %v %v", affected, err)
	}
	if got, _ := st.Entries.ByID(e.ID); got.Air.PAX.Max != 5000 {
		t.Fatal("refused correction must not change the list")
	}
	if _, _, err := st.PutEntry(fixed, true); err != nil {
		t.Fatal(err)
	}
	if st.Issued[0].Result.Lines[0].Entry.Air.PAX.Max != 5000 || st.Issued[0].Result.Lines[0].Status != StatusAccepted {
		t.Error("issued snapshot changed after correction")
	}
	// Re-assessing now shows the corrected verdict.
	if r := Assess(st.Entries, s, today); r.Lines[0].Status != StatusCAOOnly {
		t.Errorf("corrected entry not used: %s", r.Lines[0].Status)
	}
	// Supersede: reason required, only once.
	if _, err := st.Issue(s, today, "t2", 1, ""); err == nil {
		t.Error("superseded without a reason")
	}
	if _, err := st.Issue(s, today, "t2", 1, "PAX limit corrected"); err != nil {
		t.Fatal(err)
	}
	if st.SupersededBy()[1] != 2 {
		t.Error("supersession not recorded")
	}
	if _, err := st.Issue(s, today, "t3", 1, "again"); err == nil {
		t.Error("superseded twice")
	}
	if a := st.Affected(fixed); len(a) != 0 {
		t.Errorf("superseded declarations must not be listed as leftovers: %v", a)
	}
}

func TestEntryValidationAndDuplicates(t *testing.T) {
	st := New()
	if _, _, err := st.PutEntry(paint("", "II"), false); err != nil {
		t.Fatal(err)
	}
	dup := paint("", "II")
	dup.PSN = " paint. "
	dup.UN = "un 1263"
	if _, _, err := st.PutEntry(dup, false); err == nil || !strings.Contains(err.Error(), "already in the list") {
		t.Errorf("look-alike duplicate accepted: %v", err)
	}
	bad := paint("", "IV")
	bad.Class, bad.Source = "1.1D", ""
	bad.Subsidiary = []string{"3"}
	bad.Class = "3"
	bad.Air.PAX = Limit{Kind: LimitMax, Max: 0, Unit: "gal"}
	_, _, err := st.PutEntry(bad, false)
	for _, want := range []string{"packing group", "source", "repeats the primary", "more than zero", "unit", "packing instruction"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("validation missed %q: %v", want, err)
		}
	}
	ex := paint("", "")
	ex.Class = "1.1D"
	if bad := ex.Validate(); len(bad) == 0 {
		t.Error("class 1 accepted")
	}
	noEd := paint("", "I")
	noEd.Air.Edition = ""
	if bad := noEd.Validate(); len(bad) == 0 {
		t.Error("air figures without an edition accepted")
	}
	id := Entry{UN: "ID8000", PSN: "X", Class: "9", Source: "s", Sea: SeaData{Edition: "IMDG-42-24", Status: SeaPermitted}}
	id.Normalise()
	if bad := id.Validate(); len(bad) == 0 {
		t.Error("ID number with sea figures accepted")
	}
}

func TestSeaLineAndMarks(t *testing.T) {
	e := paint("E1", "II")
	e.Subsidiary = []string{"8"}
	e.Sea.MarinePollutant = true
	s := Shipment{Mode: Sea, Date: "2026-12-30", Shipper: "S", Consignee: "C", Signatory: "N", Lines: []Line{line("200", "L")}}
	r := Assess(Dataset{e}, s, today)
	if !r.Draft || !strings.Contains(strings.Join(r.Problems, " "), "flashpoint") {
		t.Fatalf("class 3 by sea needs a flashpoint: %v", r.Problems)
	}
	s.Lines[0].Flashpoint = "23"
	s.Lines[0].LithiumMark = true
	r = Assess(Dataset{e}, s, today)
	if r.Draft || r.Lines[0].Description != "UN1263, PAINT, 3 (8), PG II" {
		t.Fatalf("%v %q", r.Problems, r.Lines[0].Description)
	}
	for _, m := range []string{"Hazard label 3", "Subsidiary hazard label 8", "Marine pollutant mark", "no telephone number"} {
		if !hasMark(r.Lines[0], m) {
			t.Errorf("missing mark %q", m)
		}
	}
	if hasMark(r.Lines[0], "Cargo Aircraft Only") {
		t.Error("CAO label by sea")
	}
	e.Sea.Edition = ""
	if r := Assess(Dataset{e}, s, today); r.Lines[0].Status != StatusNotInData {
		t.Error("missing sea figures must read not in data")
	}
	d := Layout(s, Assess(Dataset{paint("E1", "II")}, s, today), "DRAFT")
	txt := d.Text()
	for _, want := range []string{"not the prescribed form", "IMDG Code, 2024 edition (Amendment 42-24)", "Minimum flashpoint: 23 °C c.c.", "Total quantity: 400 L", "national dangerous goods"} {
		if !strings.Contains(txt, want) {
			t.Errorf("declaration text lacks %q:\n%s", want, txt)
		}
	}
}

func TestCSVRoundTripAndAllOrNothing(t *testing.T) {
	e := paint("", "II")
	e.Subsidiary = []string{"8", "6.1"}
	e.Air.CAO = Limit{Kind: LimitNone, PI: "C9"}
	e.Normalise()
	raw := WriteCSV(Dataset{e})
	got, err := ParseCSV(strings.NewReader(string(raw)))
	if err != nil || len(got) != 1 {
		t.Fatal(err)
	}
	if got[0].Description(Air, "") != "UN1263, PAINT, 3 (6.1, 8), II" || got[0].Air.CAO.Kind != LimitNone || got[0].Air.PAX.Max != 5000 {
		t.Errorf("round trip lost data: %+v", got[0])
	}
	bad := string(raw) + "UN1993,X,3,,II,,src,IATA-67,1,5,L,P,,,,no,,,no\n"
	if _, err := ParseCSV(strings.NewReader(bad)); err == nil {
		t.Error("malformed row accepted")
	}
	for _, in := range []string{"", "un,psn\n", strings.Join(CSVHeader, ",") + "\n"} {
		if _, err := ParseCSV(strings.NewReader(in)); err == nil {
			t.Errorf("accepted %q", in)
		}
	}
	twice := string(raw) + strings.SplitN(string(raw), "\n", 2)[1]
	if _, err := ParseCSV(strings.NewReader(twice)); err == nil {
		t.Error("duplicate rows in one file accepted")
	}
}

func hasMark(lr LineResult, part string) bool {
	for _, m := range lr.Marks {
		if strings.Contains(m.Name, part) {
			return true
		}
	}
	return false
}

// Review: a quantity typed in another unit than the entry's limit is not "over every limit", and it
// must not fall to Cargo Aircraft Only when the passenger limit could not be compared.
func TestUnitMismatchIsNotOverTheLimit(t *testing.T) {
	aerosol := Entry{ID: "E9", UN: "UN1950", PSN: "AEROSOLS", Class: "2.1", Source: "test fixture",
		Air: AirData{Edition: "IATA-67",
			PAX: Limit{Kind: LimitMax, Max: 75000, Unit: "kg", PI: "P2"},
			CAO: Limit{Kind: LimitMax, Max: 150000, Unit: "kg", PI: "C2"}}}
	l := Line{UN: "1950", Packages: 10, PackagingType: "box", PerPackage: "12", Unit: "L"}
	r := Assess(Dataset{aerosol}, airShipment(l), today)
	lr := r.Lines[0]
	if lr.Status != StatusInvalid || !r.Draft || !strings.Contains(lr.Verdict, "give the quantity per package in kg") {
		t.Fatalf("got %s: %s", lr.Status, lr.Verdict)
	}
	if p := strings.Join(r.Problems, " "); strings.Contains(p, "over every air limit") || strings.Contains(lr.Verdict, "smaller packages") {
		t.Errorf("a unit mismatch read as a package that is too big: %s / %s", p, lr.Verdict)
	}
	aerosol.Air.CAO = Limit{Kind: LimitNone, PI: "C2"}
	if r := Assess(Dataset{aerosol}, airShipment(l), today); r.Lines[0].Status == StatusCAOOnly || r.AircraftType == "Cargo Aircraft Only" {
		t.Errorf("passenger limit could not be compared, yet the line went Cargo Aircraft Only: %s", r.Lines[0].Verdict)
	}
	l.Unit = "kg"
	if r := Assess(Dataset{aerosol}, airShipment(l), today); r.Lines[0].Status != StatusAccepted {
		t.Errorf("12 kg against 75 kg: %s", r.Lines[0].Verdict)
	}
}

// Review: pasted junk in the flashpoint and a total that overflows int64 must block, not print.
func TestFlashpointJunkAndOverflowBlock(t *testing.T) {
	s := Shipment{Mode: Sea, Date: "2026-12-30", Shipper: "S", Consignee: "C", Signatory: "N", Lines: []Line{line("200", "L")}}
	for _, fp := range []string{"NaN", "Inf", "-Inf", "1e3", "0x10", "23 C", "23,5"} {
		s.Lines[0].Flashpoint = fp
		if r := Assess(Dataset{paint("E1", "II")}, s, today); !r.Draft {
			t.Errorf("flashpoint %q accepted", fp)
		}
	}
	for _, fp := range []string{"23", "-18", "60.5"} {
		s.Lines[0].Flashpoint = fp
		if r := Assess(Dataset{paint("E1", "II")}, s, today); r.Draft {
			t.Errorf("flashpoint %q refused: %v", fp, r.Problems)
		}
	}
	s.Lines[0] = Line{UN: "1263", Packages: 10000, PackagingType: "drum", PerPackage: "999,999,999,999", Unit: "L", Flashpoint: "-5"}
	r := Assess(Dataset{paint("E1", "II")}, s, today)
	if !r.Draft || r.Lines[0].Total < 0 || !strings.Contains(strings.Join(r.Problems, " "), "too large") {
		t.Errorf("overflowing total: draft %v total %v problems %v", r.Draft, r.Lines[0].Total, r.Problems)
	}
}
