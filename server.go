package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/dangerous-goods-declaration-helper-imdg/internal/dg"
)

const maxBodyBytes = 4 << 20 // 4 MiB: a list of a few thousand rows fits

// Server wires the local web interface and the JSON API over one Store. The
// interface is served from the binary and talks to /api on the same loopback
// address. There is no outbound request of any kind.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
	now   func() time.Time // the clock; tests replace it
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux(), now: time.Now}
	s.mux.Handle("GET /", http.FileServerFS(ui))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/lookup", s.handleLookup)
	s.mux.HandleFunc("PUT /api/draft", s.handleDraft)
	s.mux.HandleFunc("PUT /api/entry", s.handlePutEntry)
	s.mux.HandleFunc("DELETE /api/entry", s.handleDeleteEntry)
	s.mux.HandleFunc("GET /api/entries.csv", s.handleExportCSV)
	s.mux.HandleFunc("POST /api/entries.csv", s.handleImportCSV)
	s.mux.HandleFunc("POST /api/issue", s.handleIssue)
	s.mux.HandleFunc("GET /api/issued/{no}", s.handleIssued)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) today() string { return s.now().Format("2006-01-02") }

type issuedView struct {
	dg.Issued
	SupersededBy int            `json:"supersededBy,omitempty"`
	Declaration  dg.Declaration `json:"declaration"`
}

type stateResponse struct {
	Today       string         `json:"today"`
	DataFile    string         `json:"dataFile"`
	Entries     dg.Dataset     `json:"entries"`
	Draft       dg.Shipment    `json:"draft"`
	Assessment  dg.Result      `json:"assessment"`
	Declaration dg.Declaration `json:"declaration"`
	Issued      []issuedView   `json:"issued"`
	Editions    []dg.Edition   `json:"editions"`
	Classes     []string       `json:"classes"`
	Units       []string       `json:"units"`
	CSVHeader   []string       `json:"csvHeader"`
}

func issuedViews(st *dg.State) []issuedView {
	by := st.SupersededBy()
	out := []issuedView{}
	for _, d := range st.Issued {
		out = append(out, issuedView{Issued: d, SupersededBy: by[d.No], Declaration: dg.Layout(d.Shipment, d.Result, stampFor(d))})
	}
	return out
}

func stampFor(d dg.Issued) string {
	return fmt.Sprintf("ISSUED No. %d, recorded %s", d.No, d.IssuedAt)
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{Today: s.today(), DataFile: s.store.Path(), Editions: dg.Editions, Classes: dg.Classes, Units: dg.Units, CSVHeader: dg.CSVHeader}
	s.store.Read(func(st *dg.State) {
		out.Entries = append(dg.Dataset{}, st.Entries...)
		out.Draft = st.Draft
		out.Assessment = dg.Assess(st.Entries, st.Draft, out.Today)
		out.Declaration = dg.Layout(st.Draft, out.Assessment, "DRAFT")
		out.Issued = issuedViews(st)
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleLookup(w http.ResponseWriter, r *http.Request) {
	un, err := dg.ParseUN(r.URL.Query().Get("un"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var found []dg.Entry
	s.store.Read(func(st *dg.State) { found = st.Entries.Lookup(un) })
	if found == nil {
		found = []dg.Entry{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"un": un, "entries": found})
}

// handleDraft saves the shipment being prepared and returns its assessment.
func (s *Server) handleDraft(w http.ResponseWriter, r *http.Request) {
	var sh dg.Shipment
	if err := decodeBody(r, &sh); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if sh.Mode != dg.Air && sh.Mode != dg.Sea {
		writeError(w, http.StatusBadRequest, fmt.Errorf("transport mode %q is not air or sea", sh.Mode))
		return
	}
	if len(sh.Lines) > 200 {
		writeError(w, http.StatusBadRequest, errors.New("at most 200 lines per declaration"))
		return
	}
	today := s.today()
	var res dg.Result
	err := s.store.Write(func(st *dg.State) error {
		st.Draft = sh
		res = dg.Assess(st.Entries, sh, today)
		return nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"assessment": res, "declaration": dg.Layout(sh, res, "DRAFT")})
}

type putEntryRequest struct {
	Entry   dg.Entry `json:"entry"`
	Confirm bool     `json:"confirm"`
}

func (s *Server) handlePutEntry(w http.ResponseWriter, r *http.Request) {
	var req putEntryRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved dg.Entry
	var affected []int
	err := s.store.Write(func(st *dg.State) error {
		var err error
		saved, affected, err = st.PutEntry(req.Entry, req.Confirm)
		return err
	})
	if errors.Is(err, dg.ErrNeedsConfirm) {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "issued declarations used the old figures", "affected": affected})
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if affected == nil {
		affected = []int{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"entry": saved, "affected": affected})
}

func (s *Server) handleDeleteEntry(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if err := s.store.Write(func(st *dg.State) error { return st.DeleteEntry(id) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"deleted": id})
}

func (s *Server) handleExportCSV(w http.ResponseWriter, r *http.Request) {
	var raw []byte
	s.store.Read(func(st *dg.State) { raw = dg.WriteCSV(st.Entries) })
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="dg-list-`+s.today()+`.csv"`)
	_, _ = w.Write(raw)
}

// handleImportCSV adds every row of an uploaded list, or none of them.
func (s *Server) handleImportCSV(w http.ResponseWriter, r *http.Request) {
	rows, err := dg.ParseCSV(io.LimitReader(r.Body, maxBodyBytes))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	err = s.store.Write(func(st *dg.State) error {
		for i, e := range rows {
			if _, _, err := st.PutEntry(e, false); err != nil {
				return fmt.Errorf("row %d: %w (nothing was imported)", i+2, err)
			}
		}
		return nil
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"imported": len(rows)})
}

type issueRequest struct {
	Shipment   dg.Shipment `json:"shipment"`
	Supersedes int         `json:"supersedes"`
	Reason     string      `json:"reason"`
}

func (s *Server) handleIssue(w http.ResponseWriter, r *http.Request) {
	var req issueRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	now := s.now()
	var d dg.Issued
	err := s.store.Write(func(st *dg.State) error {
		var err error
		d, err = st.Issue(req.Shipment, now.Format("2006-01-02"), now.Format("2006-01-02 15:04"), req.Supersedes, req.Reason)
		return err
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// handleIssued downloads one issued declaration as text. The file name holds
// only the number, never a shipper's or consignee's name.
func (s *Server) handleIssued(w http.ResponseWriter, r *http.Request) {
	no, err := strconv.Atoi(r.PathValue("no"))
	if err != nil {
		writeError(w, http.StatusBadRequest, errors.New("not a declaration number"))
		return
	}
	var text string
	s.store.Read(func(st *dg.State) {
		for _, v := range issuedViews(st) {
			if v.No == no {
				text = v.Declaration.Text()
				if v.SupersededBy != 0 {
					text = fmt.Sprintf("SUPERSEDED BY No. %d\n\n", v.SupersededBy) + text
				}
			}
		}
	})
	if text == "" {
		writeError(w, http.StatusNotFound, fmt.Errorf("declaration %d does not exist", no))
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="dg-declaration-%d.txt"`, no))
	_, _ = io.WriteString(w, text)
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
