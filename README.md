# Dangerous Goods Declaration Helper (IMDG/IATA)

Look dangerous goods up by UN number in **your own** dangerous goods list. See whether the packages are acceptable
by sea (IMDG Code) or air (IATA DGR) under the edition in force on the shipment day. Get the marks and labels each
package needs, and lay out a working copy of the declaration to transfer to the prescribed form. Part of
**Open MSME**, free open-source tools for micro and small businesses in India and the Philippines.

## What it does

- **UN-number lookup.** `1263`, `UN 1263` and `un-1263` all read as `UN1263`, and `ID8000` is kept as an IATA ID number.
  Anything that is not four digits is refused. A number with several entries (packing groups, names) must be chosen
  between. A number not in your list reads **"not in this tool's data"**, never "not dangerous".
- **Edition by mode and date.** These are kept in one table in `internal/dg/edition.go`. A date outside the table is refused.
- **Acceptability.** By air, the quantity per package is held in exact thousandths (mL or g). It is compared with the
  passenger and cargo-aircraft-only limits in your entry: a package at the limit fits, and different units are never
  compared. The verdict is one of: passenger and cargo, Cargo Aircraft Only (with the CAO packing instruction), or not
  accepted. By sea, your entry says permitted or forbidden. Class 3 by sea needs the minimum flashpoint.
- **Marks and labels** per package, each with the rule it comes from.
- **Declaration** in this tool's own working layout, kept in one file, `internal/dg/layout.go`. It is stamped
  DRAFT and cannot be issued while any problem is listed: missing data, an entry checked against another edition,
  a back-dated shipment, missing parties.
- **Issued declarations are append-only.** Each is frozen with a copy of the entries it used. A correction is a new
  declaration that supersedes the old one, with a reason. Correcting an entry first names the issued declarations
  that still carry the old figures.
- CSV import (all rows or none) and export of your list. Each issued declaration downloads as text, and the file
  name holds only the number.

## Who it's for

Small chemical, cosmetic, battery and electronics exporters in India and the Philippines who ship dangerous goods
by sea or air and cannot afford a consultant for every shipment, and who need to get the paperwork right before
the carrier checks it.

## The rules it implements

| Rule | What the tool does with it | Source (read) |
|---|---|---|
| IATA DGR 67th edition, in force 1 Jan 2026 | Air edition for shipment dates 2026-01-01 to 2026-12-31 | IATA DGR 67 Addendum 1, dated 1 Jan 2026: <https://www.iata.org/contentassets/90f8038b0eea42069554b2f4530f49ea/dgr-67-addendum-1---en---01-january-2026.pdf> (title and date seen in search, 29 Dec 2026) |
| IATA DGR 68th edition, from 1 Jan 2027; old lithium battery mark with phone number phased out | Air edition for 2027 dates; lithium mark template has no telephone number | Open MSME law check, 22 Dec 2026; <https://blog.labelmaster.com/iata-dgr-significant-changes-for-2027/> (read 29 Dec 2026) |
| IMDG Amendment 42-24 mandatory 1 Jan 2026 through 2027; 43-26 voluntary 2027, mandatory 1 Jan 2028 | Sea edition table; 2027 defaults to 42-24, 43-26 by choice | Law check, 22 Dec 2026: <https://www.imo.org/en/publications/pages/imdg%20code.aspx>, <https://www.dgmone.com/resources/dangerous-goods-regulation-changes-2027> |
| Air declaration contents and order: UN/ID number with prefix, PSN with technical name in brackets, class, subsidiary hazard in brackets, packing group; number and type of packages; quantity per package (net, or gross followed by G) within the per-package limit; packing instruction; CAO on the air waybill | Description order, quantity check and layout fields | IATA Dangerous Goods Checklist for a Non-Radioactive Shipment, **63rd edition (2022)**, items 8-14, 18, 26: <https://www.iata.org/contentassets/b08040a138dc4442a4f066e6fb99fe2a/dangerous-goods-acceptance-checklist_en-non-radioactive.pdf> (read 29 Dec 2026) |
| Air marks and labels: UN number and PSN (7.1.4.1(a)), shipper and consignee (7.1.4.1(b)), net quantity on multi-package consignments (7.1.4.1(c)), EHS mark (7.1.5.3), lithium battery mark (7.1.5.5), primary and subsidiary hazard labels (7.2.3.1), CAO label (7.2.4.2), orientation labels (7.2.4.4) | Marks list per line, each citing its checklist item | Same checklist, items 32-45. **The section numbers are from the 2022 edition: check current rules.** |
| Sea transport document: five elements in order, PG may be preceded by "PG"; MARINE POLLUTANT; minimum flashpoint (°C c.c.) for class 3 at or below 60 °C | Sea description, marine pollutant field, flashpoint required for class 3 | Maersk, "Reminder of documentation requirement for sea transportation" (IMDG 5.4), 31 May 2024: <https://www.maersk.com/news/articles/2024/05/31/reminder-of-documentation-requirement-for-sea-transportation> (read 29 Dec 2026) |
| IMDG marks and labels | Listed (UN number and PSN, hazard labels, marine pollutant mark, lithium mark, orientation arrows) **without a section reference** and marked "not read for this tool, check current rules" | Not read |
| Indian and Philippine national dangerous goods licences and training | **Not checked.** Printed on every declaration as not checked | Law check: not settled |

Every UN-list figure (PSN, class, packing group, limits, packing instructions, EmS, marine pollutant) comes from
**your** entries. The tool ships none.

## Install and run

```sh
go build
./dangerous-goods-declaration-helper-imdg -addr 127.0.0.1:8080 -data ./dangerous-goods-declaration-helper-imdg-data.json
go test ./...
```

Go 1.25 or later, standard library only. Open the printed address. The `docs/` folder is the explainer page
(GitHub Pages), with a worked example whose figures are made up.

## Scope and accuracy

- **It does not make a shipment compliant**, and it does not replace a trained shipper's sign-off. It checks your
  declaration against your own entries and the edition table, nothing more.
- **The declaration layout is this tool's own working layout**, not the prescribed IATA Shipper's Declaration or the
  IMO multimodal dangerous goods form. Copy it onto the current prescribed form and sign the certification
  statement there.
- **No UN data is supplied.** An entry is only as right as what you typed. Each entry needs a named source and the
  edition it was checked against, and an entry checked against a different edition blocks the declaration.
- **Not covered:** limited and excepted quantities, Q values for mixed packages, overpacks, IMDG packing
  instructions, stowage and segregation, container packing certificates, operator and State variations, UN
  specification packaging marks, whether the lithium battery mark applies (you decide per line), and classes 1 and 7
  (refused).
- **The edition table runs out** on 31 Dec 2027 for air and 31 Dec 2028 for sea. Later dates are refused until the
  table in `internal/dg/edition.go` is updated from a source.
- **Your data** is one JSON file on this machine, written atomically with owner-only permissions (0600). It holds your list, the draft
  and the issued declarations, including shipper and consignee names and addresses. Anyone who can read that file
  (your user account, an administrator, a backup) can read them. Nothing is logged or sent anywhere. The tool
  makes no outbound network call.
- For other export paperwork, see the sibling tools in the [Open MSME catalog](https://sreenivas-sadhu-prabhakara.github.io/openmsme/):
  HS & AHTN Code Finder, One-Entry Export Document Set, and Road hazmat TREM card pack for the road leg in India.

MIT licensed.
