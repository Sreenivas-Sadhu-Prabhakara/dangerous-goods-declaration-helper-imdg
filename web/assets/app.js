/* Dangerous Goods Declaration Helper: the local interface.
 *
 * Every rule lives in the Go package behind /api. This file sends what was
 * typed and draws the answers; it judges nothing itself. Everything is built
 * with createElement and textContent: names and addresses are whatever the
 * user typed and go into the page as text, never as markup. */
(function () {
  "use strict";

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }
  function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }
  function byId(id) { return document.getElementById(id); }
  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }
  function api(method, path, body, raw) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = raw ? "text/csv" : "application/json";
      options.body = raw ? body : JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      return response.json().then(function (payload) {
        if (!response.ok) {
          var e = new Error((payload && payload.error) || ("the tool returned " + response.status));
          e.status = response.status; e.payload = payload;
          throw e;
        }
        return payload;
      });
    });
  }
  function option(value, label) { var o = el("option", null, label); o.value = value; return o; }
  function field(label, input) {
    var f = el("div", "field");
    var l = el("label", null, label);
    if (!input.id) input.id = "f" + Math.random().toString(36).slice(2);
    l.htmlFor = input.id;
    f.appendChild(l); f.appendChild(input);
    return f;
  }
  function normUN(raw) {
    var s = String(raw || "").toUpperCase().replace(/[\s-]/g, "");
    if (/^\d{4}$/.test(s)) s = "UN" + s;
    return s;
  }

  var state = null;
  var supersede = null; // {no, reason} while correcting an issued declaration

  /* ---------- tabs ---------- */
  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-tab]"));
  function show(name) {
    tabs.forEach(function (b) {
      var on = b.getAttribute("data-tab") === name;
      b.setAttribute("aria-pressed", on ? "true" : "false");
      byId("panel-" + b.getAttribute("data-tab")).hidden = !on;
    });
    flash("");
  }
  tabs.forEach(function (b) { b.addEventListener("click", function () { show(b.getAttribute("data-tab")); }); });

  /* ---------- load ---------- */
  function load() {
    return api("GET", "api/state").then(function (s) {
      state = s;
      byId("data-file").textContent = s.dataFile.split(/[\\/]/).pop();
      byId("data-file").title = "Data file: " + s.dataFile;
      byId("data-path").textContent = "Your data file: " + s.dataFile + ". It holds your list, the draft and every issued declaration, with names and addresses. Anyone who can read this file on this computer can read them; it is created readable by your user account only.";
      byId("empty-warning").hidden = s.entries.length > 0;
      fillStatic();
      drawEntries();
      fillDraft(s.draft);
      drawResult(s.assessment, s.declaration);
      drawIssued();
    }).catch(fail);
  }

  var staticDone = false;
  function fillStatic() {
    if (staticDone) return;
    staticDone = true;
    var cls = byId("e-class");
    state.classes.forEach(function (c) { cls.appendChild(option(c, c)); });
    ["pax", "cao"].forEach(function (k) {
      var kind = byId("e-" + k + "-kind");
      [["", "Not entered"], ["max", "Maximum per package"], ["nolimit", "No limit"], ["forbidden", "Forbidden"]].forEach(function (p) { kind.appendChild(option(p[0], p[1])); });
      var unit = byId("e-" + k + "-unit");
      unit.appendChild(option("", "Choose"));
      state.units.forEach(function (u) { unit.appendChild(option(u, u)); });
    });
    state.editions.forEach(function (e) {
      byId(e.mode === "air" ? "e-air-ed" : "e-sea-ed").appendChild(option(e.id, e.name));
    });
    var body = byId("editions").querySelector("tbody");
    state.editions.forEach(function (e) {
      var tr = el("tr");
      [["Edition", e.name + ". " + e.note], ["Mode", e.mode], ["Used for shipments", e.from + " to " + e.to], ["Mandatory from", e.mandatory]].forEach(function (c) {
        var td = el("td", null, c[1]); td.setAttribute("data-label", c[0]); tr.appendChild(td);
      });
      var td = el("td"); td.setAttribute("data-label", "Source");
      var a = el("a", "src", e.source.replace(/^https?:\/\//, "").split("/")[0]); a.href = e.source; a.rel = "noreferrer";
      td.appendChild(a); tr.appendChild(td);
      body.appendChild(tr);
    });
    byId("csv-columns").textContent = "CSV columns, in this order: " + state.csvHeader.join(", ") + ". Limits are a number, \"no limit\" or \"forbidden\"; subsidiary hazards are separated by \";\".";
  }

  /* ---------- entries ---------- */
  function limitText(l) {
    if (!l || !l.kind) return "not entered";
    if (l.kind === "forbidden") return "forbidden";
    if (l.kind === "nolimit") return "no limit, PI " + l.pi;
    return "max " + milli(l.max) + " " + l.unit + " per package, PI " + l.pi;
  }
  function milli(m) {
    var neg = m < 0; if (neg) m = -m;
    var w = Math.floor(m / 1000), f = m % 1000;
    var s = String(w) + (f ? "." + String(f + 1000).slice(1).replace(/0+$/, "") : "");
    return neg ? "-" + s : s;
  }
  function entryCard(e, withActions) {
    var card = el("div", "entry");
    var head = el("p", "ehead");
    head.appendChild(el("strong", null, e.un + " " + e.psn));
    head.appendChild(el("span", "chip", "Class " + e.class + (e.subsidiary && e.subsidiary.length ? " (" + e.subsidiary.join(", ") + ")" : "") + (e.pg ? " · PG " + e.pg : " · no PG")));
    card.appendChild(head);
    var dl = el("dl", "kv");
    function row(k, v) { dl.appendChild(el("dt", null, k)); dl.appendChild(el("dd", null, v)); }
    if (e.air.edition) {
      row("Air", "checked against " + e.air.edition);
      row("Passenger aircraft", limitText(e.air.pax));
      row("Cargo aircraft only", limitText(e.air.cao));
    } else row("Air", "no air figures: not in this tool's data");
    if (e.sea.edition) row("Sea", e.sea.status + ", checked against " + e.sea.edition + (e.sea.ems ? ", EmS " + e.sea.ems : "") + (e.sea.marinePollutant ? ", marine pollutant" : ""));
    else row("Sea", "no sea figures: not in this tool's data");
    row("Source", e.source);
    card.appendChild(dl);
    if (withActions) {
      var acts = el("div", "btnrow");
      var edit = el("button", "btn ghost", "Edit"); edit.type = "button";
      edit.addEventListener("click", function () { editEntry(e); });
      var del = el("button", "btn ghost", "Delete"); del.type = "button";
      del.addEventListener("click", function () {
        if (!window.confirm("Delete " + e.un + " " + e.psn + " from your list? Issued declarations keep their own copy.")) return;
        api("DELETE", "api/entry?id=" + encodeURIComponent(e.id)).then(function () { flash("Deleted.", "ok"); return load(); }).catch(fail);
      });
      acts.appendChild(edit); acts.appendChild(del);
      card.appendChild(acts);
    }
    return card;
  }
  function drawEntries() {
    var host = byId("entries"); clear(host);
    if (!state.entries.length) { host.appendChild(el("p", "empty", "No entries yet. Nothing can be classified until you add them.")); return; }
    state.entries.forEach(function (e) { host.appendChild(entryCard(e, true)); });
  }
  function editEntry(e) {
    byId("entry-title").textContent = "Correct entry " + e.id;
    byId("e-id").value = e.id; byId("e-un").value = e.un; byId("e-psn").value = e.psn;
    byId("e-class").value = e.class; byId("e-pg").value = e.pg; byId("e-sub").value = (e.subsidiary || []).join(";");
    byId("e-source").value = e.source; byId("e-label").value = e.primaryLabel;
    byId("e-air-ed").value = e.air.edition;
    ["pax", "cao"].forEach(function (k) {
      var l = e.air[k];
      byId("e-" + k + "-kind").value = l.kind; byId("e-" + k + "-max").value = l.kind === "max" ? milli(l.max) : "";
      byId("e-" + k + "-unit").value = l.unit || ""; byId("e-" + k + "-pi").value = l.pi;
    });
    byId("e-ehs").checked = e.air.ehsMark;
    byId("e-sea-ed").value = e.sea.edition; byId("e-sea-status").value = e.sea.status; byId("e-ems").value = e.sea.ems; byId("e-mp").checked = e.sea.marinePollutant;
    byId("entry-form").scrollIntoView();
  }
  function resetEntry() {
    byId("entry-form").reset(); byId("e-id").value = ""; byId("entry-title").textContent = "Add an entry";
  }
  byId("entry-reset").addEventListener("click", resetEntry);
  function readLimit(k) {
    var kind = byId("e-" + k + "-kind").value, max = byId("e-" + k + "-max").value.trim();
    var l = { kind: kind, max: 0, unit: byId("e-" + k + "-unit").value, pi: byId("e-" + k + "-pi").value };
    if (kind === "max") {
      // The server parses quantities; this only moves the typed text to thousandths when it is a plain number.
      // A comma is only a well-formed thousands separator (1,000 or 1,00,000), as on the server.
      if (/,/.test(max)) {
        if (!/^\d{1,3}(,\d{3})+(\.\d+)?$/.test(max) && !/^\d{1,2}(,\d{2})*,\d{3}(\.\d+)?$/.test(max)) throw new Error("Max per package " + JSON.stringify(max) + ": a comma is accepted only as a thousands separator (1,000 or 1,00,000); use a point for decimals.");
        max = max.replace(/,/g, "");
      }
      if (!/^\d+(\.\d{1,3})?$/.test(max)) throw new Error("Max per package " + JSON.stringify(max) + ": type digits with a point for decimals, at most three decimals.");
      var p = max.split("."); l.max = Number(p[0]) * 1000 + Number(((p[1] || "") + "000").slice(0, 3));
    }
    return l;
  }
  function saveEntry(confirmed) {
    var entry;
    try {
      entry = {
        id: byId("e-id").value, un: byId("e-un").value, psn: byId("e-psn").value, class: byId("e-class").value,
        subsidiary: byId("e-sub").value.split(/[;,]/).map(function (s) { return s.trim(); }).filter(Boolean),
        pg: byId("e-pg").value, primaryLabel: byId("e-label").value, source: byId("e-source").value,
        air: { edition: byId("e-air-ed").value, pax: readLimit("pax"), cao: readLimit("cao"), ehsMark: byId("e-ehs").checked },
        sea: { edition: byId("e-sea-ed").value, status: byId("e-sea-status").value, ems: byId("e-ems").value, marinePollutant: byId("e-mp").checked }
      };
    } catch (err) { fail(err); return; }
    api("PUT", "api/entry", { entry: entry, confirm: !!confirmed }).then(function (res) {
      var msg = "Saved " + res.entry.un + " " + res.entry.psn + ".";
      if (res.affected.length) msg += " Issued declarations No. " + res.affected.join(", ") + " still show the old figures: supersede them if they were wrong.";
      flash(msg, res.affected.length ? "bad" : "ok");
      resetEntry();
      return load();
    }).catch(function (err) {
      if (err.status === 409 && err.payload && err.payload.affected) {
        if (window.confirm("Issued declarations No. " + err.payload.affected.join(", ") + " used the old figures and will keep them. Save the correction anyway?")) saveEntry(true);
        return;
      }
      fail(err);
    });
  }
  byId("entry-form").addEventListener("submit", function (ev) { ev.preventDefault(); saveEntry(false); });
  byId("e-air-ed").addEventListener("change", function () {
    if (!byId("e-air-ed").value) ["pax", "cao"].forEach(function (k) { byId("e-" + k + "-kind").value = ""; });
  });
  byId("import-file").addEventListener("change", function () {
    var file = byId("import-file").files[0];
    if (!file) return;
    file.text().then(function (text) { return api("POST", "api/entries.csv", text, true); })
      .then(function (res) { flash("Imported " + res.imported + " entries.", "ok"); return load(); })
      .catch(fail)
      .then(function () { byId("import-file").value = ""; });
  });

  /* ---------- lookup ---------- */
  byId("lookup-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var host = byId("lookup-result"); clear(host);
    api("GET", "api/lookup?un=" + encodeURIComponent(byId("lookup-un").value)).then(function (res) {
      if (!res.entries.length) {
        var box = el("div", "verdict unknown");
        box.appendChild(el("p", "v", res.un + " is not in this tool's data"));
        box.appendChild(el("p", "sub", "That does not mean it is not dangerous goods. Add the entry from your copy of the regulations under Your DG list."));
        host.appendChild(box);
        return;
      }
      if (res.entries.length > 1) host.appendChild(el("p", "warnbox", res.un + " has " + res.entries.length + " entries in your list. Choose the one that fits the goods (packing group or name) on the declaration."));
      res.entries.forEach(function (e) { host.appendChild(entryCard(e, false)); });
    }).catch(fail);
  });

  /* ---------- the draft ---------- */
  var lines = [];
  function blankLine() { return { un: "", entryId: "", technical: "", packages: 1, packagingType: "", perPackage: "", unit: "L", flashpoint: "", lithiumMark: false, orientation: false }; }

  function fillDraft(d) {
    byId("s-mode").value = d.mode || "air";
    byId("s-date").value = d.date || state.today;
    fillEditionChoice(d.edition || "");
    byId("s-shipper").value = d.shipper || ""; byId("s-consignee").value = d.consignee || "";
    byId("s-ref").value = d.reference || ""; byId("s-from").value = d.from || ""; byId("s-to").value = d.to || "";
    byId("s-phone").value = d.emergencyPhone || ""; byId("s-sign").value = d.signatory || ""; byId("s-place").value = d.place || "";
    lines = (d.lines && d.lines.length) ? d.lines.map(function (l) { return Object.assign(blankLine(), l); }) : [blankLine()];
    modeLabels();
    drawLines();
  }
  function fillEditionChoice(chosen) {
    var sel = byId("s-edition"), mode = byId("s-mode").value, day = byId("s-date").value;
    clear(sel);
    sel.appendChild(option("", "The one in force"));
    state.editions.forEach(function (e) {
      if (e.mode === mode && e.from <= day && day <= e.to) sel.appendChild(option(e.id, e.name));
    });
    sel.value = chosen;
    if (sel.value !== chosen) sel.value = "";
  }
  function modeLabels() {
    var air = byId("s-mode").value === "air";
    byId("s-ref-label").textContent = air ? "Air waybill number" : "Booking or reference number";
    byId("s-from-label").textContent = air ? "Airport of departure" : "Port of loading";
    byId("s-to-label").textContent = air ? "Airport of destination" : "Port of discharge";
  }
  function readDraft() {
    return {
      mode: byId("s-mode").value, date: byId("s-date").value, edition: byId("s-edition").value,
      shipper: byId("s-shipper").value, consignee: byId("s-consignee").value, reference: byId("s-ref").value,
      from: byId("s-from").value, to: byId("s-to").value, emergencyPhone: byId("s-phone").value,
      signatory: byId("s-sign").value, place: byId("s-place").value,
      lines: lines.map(function (l) { return Object.assign({}, l, { packages: parseInt(l.packages, 10) || 0 }); })
    };
  }

  function drawLines() {
    var host = byId("lines"); clear(host);
    var sea = byId("s-mode").value === "sea";
    lines.forEach(function (l, i) {
      var box = el("fieldset", "group line");
      box.appendChild(el("legend", null, "Line " + (i + 1)));
      var grid = el("div", "row3");
      var un = el("input"); un.type = "text"; un.value = l.un; un.placeholder = "UN0000"; un.autocomplete = "off";
      un.addEventListener("change", function () { l.un = un.value; l.entryId = ""; changed(true); }); // a new UN number voids the entry chosen for the old one
      grid.appendChild(field("UN number", un));
      var matches = state.entries.filter(function (e) { return e.un === normUN(l.un); });
      if (matches.length > 1) {
        var pick = el("select");
        pick.appendChild(option("", "Choose the entry"));
        matches.forEach(function (e) { pick.appendChild(option(e.id, e.psn + (e.pg ? ", PG " + e.pg : ""))); });
        pick.value = l.entryId;
        pick.addEventListener("change", function () { l.entryId = pick.value; changed(); });
        grid.appendChild(field("Which entry", pick));
      }
      var tech = el("input"); tech.type = "text"; tech.value = l.technical;
      tech.addEventListener("change", function () { l.technical = tech.value; changed(); });
      grid.appendChild(field("Technical name, if required (n.o.s.)", tech));
      box.appendChild(grid);

      var g2 = el("div", "row3");
      var pk = el("input"); pk.type = "number"; pk.min = "1"; pk.step = "1"; pk.value = l.packages;
      pk.addEventListener("change", function () { l.packages = pk.value; changed(); });
      g2.appendChild(field("Number of packages", pk));
      var pt = el("input"); pt.type = "text"; pt.value = l.packagingType; pt.placeholder = "e.g. fibreboard box";
      pt.addEventListener("change", function () { l.packagingType = pt.value; changed(); });
      g2.appendChild(field("Type of packaging", pt));
      var q = el("input"); q.type = "text"; q.inputMode = "decimal"; q.value = l.perPackage;
      q.addEventListener("change", function () { l.perPackage = q.value; changed(); });
      g2.appendChild(field("Quantity per package", q));
      box.appendChild(g2);

      var g3 = el("div", "row3");
      var u = el("select");
      state.units.forEach(function (x) { u.appendChild(option(x, x)); });
      u.value = l.unit;
      u.addEventListener("change", function () { l.unit = u.value; changed(); });
      g3.appendChild(field("Unit", u));
      if (sea) {
        var fp = el("input"); fp.type = "text"; fp.inputMode = "decimal"; fp.value = l.flashpoint;
        fp.addEventListener("change", function () { l.flashpoint = fp.value; changed(); });
        g3.appendChild(field("Flashpoint °C closed cup (class 3)", fp));
      }
      box.appendChild(g3);
      [["lithiumMark", "Lithium battery mark applies (you decide from the battery's section and rating)"], ["orientation", "Liquids in inner packagings: orientation arrows"]].forEach(function (c) {
        var lab = el("label", "check"); var cb = el("input"); cb.type = "checkbox"; cb.checked = !!l[c[0]];
        cb.addEventListener("change", function () { l[c[0]] = cb.checked; changed(); });
        lab.appendChild(cb); lab.appendChild(document.createTextNode(" " + c[1])); box.appendChild(lab);
      });
      if (lines.length > 1) {
        var rm = el("button", "btn ghost", "Remove line " + (i + 1)); rm.type = "button";
        rm.addEventListener("click", function () { lines.splice(i, 1); changed(true); });
        box.appendChild(rm);
      }
      host.appendChild(box);
    });
  }
  byId("add-line").addEventListener("click", function () { lines.push(blankLine()); changed(true); });

  var timer = null;
  function changed(redraw) {
    if (redraw) drawLines();
    clearTimeout(timer);
    timer = setTimeout(saveDraft, 250);
  }
  function saveDraft() {
    return api("PUT", "api/draft", readDraft()).then(function (res) { drawResult(res.assessment, res.declaration); }).catch(fail);
  }
  ["s-shipper", "s-consignee", "s-ref", "s-from", "s-to", "s-phone", "s-sign", "s-place", "s-edition"].forEach(function (id) {
    byId(id).addEventListener("change", function () { changed(); });
  });
  byId("s-mode").addEventListener("change", function () { fillEditionChoice(""); modeLabels(); changed(true); }); // the edition belongs to the old mode
  byId("s-date").addEventListener("change", function () { fillEditionChoice(byId("s-edition").value); changed(); });

  function drawResult(r, decl) {
    var host = byId("verdict"); clear(host);
    var box = el("div", "verdict " + (r.draft ? "no" : "yes"));
    box.appendChild(el("p", "k", r.edition ? r.edition.name : "No edition"));
    box.appendChild(el("p", "v", r.draft ? "DRAFT: " + r.problems.length + " thing" + (r.problems.length === 1 ? "" : "s") + " to fix before it can be issued" : "Ready to issue" + (r.aircraftType ? " · " + r.aircraftType : "")));
    if (r.otherEditions && r.otherEditions.length) box.appendChild(el("p", "sub", "Also allowed on this date: " + r.otherEditions.map(function (e) { return e.name; }).join("; ") + ". Choose it under Edition if your carrier uses it."));
    host.appendChild(box);
    if (r.problems.length) {
      var ul = el("ul", "reasons");
      r.problems.forEach(function (p) { ul.appendChild(el("li", null, p)); });
      host.appendChild(ul);
    }
    byId("issue").disabled = r.draft;
    drawDecl(byId("draft-doc"), decl);
  }

  function drawDecl(host, d) {
    clear(host);
    var doc = el("article", "decl");
    doc.appendChild(el("p", "stamp" + (d.stamp === "DRAFT" ? " draft" : ""), d.stamp));
    doc.appendChild(el("h3", null, d.title));
    doc.appendChild(kv(d.header));
    (d.lines || []).forEach(function (l, i) {
      var sec = el("section", "dline");
      sec.appendChild(el("h4", null, "Line " + (i + 1)));
      sec.appendChild(kv(l.fields));
      if (l.marks && l.marks.length) {
        sec.appendChild(el("p", "mhead", "Marks and labels on each package"));
        var ul = el("ul", "marks");
        l.marks.forEach(function (m) { var li = el("li"); li.appendChild(el("span", null, m.name)); li.appendChild(el("span", "basis", m.basis)); ul.appendChild(li); });
        sec.appendChild(ul);
      }
      doc.appendChild(sec);
    });
    doc.appendChild(kv(d.footer));
    if (d.problems && d.problems.length) {
      doc.appendChild(el("p", "mhead", "Not ready to issue"));
      var pl = el("ul", "reasons"); d.problems.forEach(function (p) { pl.appendChild(el("li", null, p)); }); doc.appendChild(pl);
    }
    var nl = el("ul", "notices"); (d.notices || []).forEach(function (n) { nl.appendChild(el("li", null, n)); }); doc.appendChild(nl);
    host.appendChild(doc);
  }
  function kv(fields) {
    var dl = el("dl", "kv");
    fields.forEach(function (f) { dl.appendChild(el("dt", null, f.label)); dl.appendChild(el("dd", null, f.value || "—")); });
    return dl;
  }

  byId("issue").addEventListener("click", function () {
    clearTimeout(timer);
    var body = { shipment: readDraft(), supersedes: supersede ? supersede.no : 0, reason: supersede ? byId("supersede-reason").value : "" };
    api("PUT", "api/draft", body.shipment).then(function () { return api("POST", "api/issue", body); }).then(function (d) {
      flash("Issued declaration No. " + d.no + ". It is frozen; find it under Issued.", "ok");
      supersede = null; drawSupersede();
      return load();
    }).catch(fail);
  });
  byId("print-draft").addEventListener("click", function () { window.print(); });
  byId("clear-draft").addEventListener("click", function () {
    if (!window.confirm("Clear the form and start a new declaration?")) return;
    supersede = null; drawSupersede();
    api("GET", "api/state").then(function (s) { // today is taken now, not when the page was opened
      state = s;
      fillDraft({ mode: byId("s-mode").value, date: s.today, lines: [] });
      return saveDraft();
    }).catch(fail);
  });

  function drawSupersede() {
    var note = byId("supersede-note"); clear(note);
    note.hidden = !supersede;
    if (!supersede) return;
    note.appendChild(document.createTextNode("This declaration will supersede No. " + supersede.no + ". "));
    var inp = el("input"); inp.type = "text"; inp.id = "supersede-reason"; inp.placeholder = "why the earlier one was wrong";
    var lab = el("label", null, "Reason "); lab.htmlFor = "supersede-reason";
    note.appendChild(lab); note.appendChild(inp);
  }

  /* ---------- issued ---------- */
  function drawIssued() {
    var host = byId("issued-list"); clear(host);
    clear(byId("issued-doc"));
    if (!state.issued.length) { host.appendChild(el("p", "empty", "Nothing issued yet.")); return; }
    state.issued.slice().reverse().forEach(function (d) {
      var card = el("div", "entry");
      var head = el("p", "ehead");
      head.appendChild(el("strong", null, "No. " + d.no + " · " + (d.shipment.mode === "air" ? "Air" : "Sea") + " · shipment " + d.shipment.date));
      head.appendChild(el("span", "chip" + (d.supersededBy ? " red" : " green"), d.supersededBy ? "superseded by No. " + d.supersededBy : "current"));
      card.appendChild(head);
      var meta = "Recorded " + d.issuedAt + (d.supersedes ? " · supersedes No. " + d.supersedes + " (" + d.reason + ")" : "") + " · " + d.result.lines.map(function (l) { return l.description; }).join("; ");
      card.appendChild(el("p", "sub2", meta));
      var acts = el("div", "btnrow");
      var view = el("button", "btn ghost", "View and print"); view.type = "button";
      view.addEventListener("click", function () { drawDecl(byId("issued-doc"), d.declaration); byId("issued-doc").scrollIntoView(); });
      var dl = el("a", "btn ghost", "Download text"); dl.href = "api/issued/" + d.no; dl.setAttribute("download", "");
      acts.appendChild(view); acts.appendChild(dl);
      if (!d.supersededBy) {
        var fix = el("button", "btn ghost", "Correct it (supersede)"); fix.type = "button";
        fix.addEventListener("click", function () {
          supersede = { no: d.no };
          fillDraft(Object.assign({}, d.shipment, { date: d.shipment.date < state.today ? state.today : d.shipment.date }));
          drawSupersede(); show("decl"); saveDraft();
        });
        acts.appendChild(fix);
      }
      card.appendChild(acts);
      host.appendChild(card);
    });
  }

  load();
})();
