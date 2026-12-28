package dg

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
)

// Issued is a declaration as it was issued: the shipment, the assessment and
// the entries it used are frozen inside it, so a later correction to the list
// cannot change what was handed over. Issued declarations are never edited or
// deleted. A mistake is put right by issuing a new one that supersedes it.
type Issued struct {
	No         int      `json:"no"`
	IssuedAt   string   `json:"issuedAt"` // when it was recorded in this tool (local time)
	Supersedes int      `json:"supersedes,omitempty"`
	Reason     string   `json:"reason,omitempty"`
	Shipment   Shipment `json:"shipment"`
	Result     Result   `json:"result"`
}

// State is everything the tool keeps.
type State struct {
	Entries   Dataset  `json:"entries"`
	NextEntry int      `json:"nextEntry"`
	Draft     Shipment `json:"draft"`
	Issued    []Issued `json:"issued"`
}

// New is an empty state: no dangerous goods list, nothing issued.
func New() *State {
	return &State{Entries: Dataset{}, Issued: []Issued{}, NextEntry: 1, Draft: Shipment{Mode: Air}}
}

// Normalise repairs nil slices after loading.
func (s *State) Normalise() {
	if s.Entries == nil {
		s.Entries = Dataset{}
	}
	if s.Issued == nil {
		s.Issued = []Issued{}
	}
	if s.NextEntry < 1 {
		s.NextEntry = 1
	}
	if s.Draft.Mode == "" {
		s.Draft.Mode = Air
	}
}

// ErrNeedsConfirm is returned when a correction would leave issued
// declarations showing the old figures and the operator has not yet said so.
var ErrNeedsConfirm = errors.New("issued declarations used the old figures")

// Affected lists the issued, not superseded, declarations whose frozen copy
// of entry id differs from e.
func (s *State) Affected(e Entry) []int {
	var out []int
	superseded := s.SupersededBy()
	for _, d := range s.Issued {
		if superseded[d.No] != 0 {
			continue
		}
		for _, l := range d.Result.Lines {
			if l.Entry != nil && l.Entry.ID == e.ID && !reflect.DeepEqual(*l.Entry, e) {
				out = append(out, d.No)
				break
			}
		}
	}
	return out
}

// PutEntry adds an entry (empty ID) or corrects one. A correction that would
// leave issued declarations on the old figures is refused with
// ErrNeedsConfirm and the list of them, until confirm is true.
func (s *State) PutEntry(e Entry, confirm bool) (Entry, []int, error) {
	e.Normalise()
	if bad := e.Validate(); len(bad) > 0 {
		return e, nil, errors.New(strings.Join(bad, "; "))
	}
	if e.ID != "" {
		if _, ok := s.Entries.ByID(e.ID); !ok {
			return e, nil, fmt.Errorf("entry %s does not exist", e.ID)
		}
	}
	if x, ok := s.Entries.Conflict(e); ok {
		return e, nil, fmt.Errorf("%s %s%s is already in the list as entry %s", x.UN, x.PSN, pgSuffix(x.PG), x.ID)
	}
	if e.ID == "" {
		e.ID = fmt.Sprintf("E%d", s.NextEntry)
		s.NextEntry++
		s.Entries = append(s.Entries, e)
		return e, nil, nil
	}
	affected := s.Affected(e)
	if len(affected) > 0 && !confirm {
		return e, affected, ErrNeedsConfirm
	}
	for i := range s.Entries {
		if s.Entries[i].ID == e.ID {
			s.Entries[i] = e
		}
	}
	return e, affected, nil
}

func pgSuffix(pg string) string {
	if pg == "" {
		return ""
	}
	return " PG " + pg
}

// DeleteEntry removes an entry from the list. Issued declarations keep their
// frozen copy of it.
func (s *State) DeleteEntry(id string) error {
	for i, e := range s.Entries {
		if e.ID == id {
			s.Entries = append(s.Entries[:i], s.Entries[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("entry %s does not exist", id)
}

// SupersededBy maps a declaration number to the number that superseded it.
func (s *State) SupersededBy() map[int]int {
	out := map[int]int{}
	for _, d := range s.Issued {
		if d.Supersedes != 0 {
			out[d.Supersedes] = d.No
		}
	}
	return out
}

// Issue freezes the shipment as the next declaration. It refuses while the
// assessment lists any problem. supersedes is 0, or the number of an issued,
// not yet superseded declaration this one replaces, with a reason.
func (s *State) Issue(sh Shipment, today, now string, supersedes int, reason string) (Issued, error) {
	r := Assess(s.Entries, sh, today)
	if r.Draft {
		return Issued{}, fmt.Errorf("not ready to issue: %s", strings.Join(r.Problems, "; "))
	}
	if supersedes != 0 {
		found := false
		for _, d := range s.Issued {
			found = found || d.No == supersedes
		}
		if !found {
			return Issued{}, fmt.Errorf("declaration %d does not exist", supersedes)
		}
		if by := s.SupersededBy()[supersedes]; by != 0 {
			return Issued{}, fmt.Errorf("declaration %d is already superseded by %d", supersedes, by)
		}
		if strings.TrimSpace(reason) == "" {
			return Issued{}, errors.New("say why the earlier declaration is being superseded")
		}
	}
	d := Issued{No: len(s.Issued) + 1, IssuedAt: now, Supersedes: supersedes, Reason: strings.TrimSpace(reason), Shipment: sh, Result: r}
	s.Issued = append(s.Issued, d)
	return d, nil
}
