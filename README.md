# TESDA Dual-Training & Enterprise-Based Training Manager

A single-binary programme workspace for Philippine **enterprise-based training under RA 12063**. It
registers each trainee's training agreement and maps in-school against in-plant competency hours. It logs
attendance at both sites, checks the allowance against the minimum wage in force on each day trained, and
compiles the monitoring and training-expense deduction working reports.

Part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/), free offline tools for micro and
small businesses. Explainer: <https://sreenivas-sadhu-prabhakara.github.io/tesda-dual-training-enterprise-based/>

> **RA 7686 (Dual Training System Act) is repealed** by RA 12063 s.36. This tool applies RA 12063 and
> asks which of its three programme types each agreement is. A programme registered under RA 7686 can be
> marked as such, with its certificate expiry. It stays valid until TESDA revalidates it (s.31).

## What it does

- **Agreements** hold the programme type (General EBET, Apprenticeship, Upskilling), partner enterprise,
  dates, wage area and class, agreed daily allowance (a line per yearly step) and a competency plan with
  school and plant hours. An agreement over 6 months (General EBET), over 3 years (any type), or for an
  apprentice under 18 is refused, with the section that forbids it. A change is a new revision with a reason,
  and earlier revisions stay in the file.
- **Attendance** is a register: no edit and no delete. A correction or a cancellation is a new entry that names
  the one it replaces, and both stay listed. Totals come only from the entries nothing replaces, so a
  correction recorded late gives the same totals as one recorded in order. A future day is refused. Two
  entries on the same day and site are flagged for checking.
- **Allowance check** for any agreement and dates. Each day trained uses the minimum wage in force on that
  day. A day under 8 hours counts its share. Apprentice overtime is priced at the hourly rate plus 25%. The
  total is rounded once, up to the centavo. A day with no known rate makes the result **"cannot check"**,
  never "paid". A result that uses an unconfirmed wage row is stamped **DRAFT**. Payments count only
  when their whole pay period lies inside the dates checked. The tool also flags an agreed rate below the floor
  and an apprenticeship anniversary with no increase.
- **Hour limits** are read from hours summed over both sites, and every finding names its rule. A period with no
  attendance says nothing was checked.
- **Trainee cap** per enterprise: distinct non-upskilling trainees against 20% of the regular employees recorded
  on or before the day. With no headcount the result is "cannot check".
- **Monitoring report** (screen and CSV) and the **s.20 additional deduction** for a calendar year.

## Who it's for

TVET providers and partner establishments running enterprise-based training (formerly dual training) in the
Philippines: the training officer, the HR or payroll person at the enterprise, and whoever prepares the
monitoring and incentive paperwork.

## The named rules it implements

| Rule | Where it is applied | Source (read on) |
|---|---|---|
| RA 7686 repealed; existing programmes valid until TESDA revalidates them | legacy flag, certificate-expiry breach | RA 12063 ss.31, 36 — <https://lawphil.net/statutes/repacts/ra2024/ra_12063_2024.html> (29 Dec 2026) |
| General EBET within 6 months | agreement refused | RA 12063 s.4(f) — same |
| No programme over 3 years | agreement refused | RA 12063 s.11 — same |
| Apprentice at least 18 | agreement refused | RA 12063 s.4(a) — same |
| Apprentice allowance ≥ 75% of applicable minimum wage; yearly increase over 1 year (no amount set) | allowance check; anniversary warning | RA 12063 s.13(b) — same |
| Apprentice 8 h/day, overtime ≤ 2 h/day at +25% of hourly rate | breach; overtime pricing | RA 12063 s.13(b). The Act prints "twenty-five (24%)"; the implementing rules say 25%. The tool uses 25 — <https://dev.lawyerly.ph/laws/99251> (rules dated 28 Feb 2025, via the Open MSME law check of 22 Dec 2026) |
| Apprentice at most 6 days a week | breach | RA 12063 implementing rules — same |
| General EBET ≤ 8 h/day; minors ≤ 40 h/week, never overtime | breach (minor rules applied to every type) | RA 12063 s.13(a) — lawphil, as above |
| General EBET allowance: transport, meals, agreed costs; no wage percentage | no floor; checked against agreed amount | RA 12063 s.13(a) |
| Upskilling: full wages and benefits | checked against the minimum wage only | RA 12063 s.13(c) |
| Trainees ≤ 20% of regular employees, upskilling excepted | cap check | RA 12063 s.25 |
| Additional deduction 50% to 31 Dec 2027, 75% from 1 Jan 2028, ≤ lower of 5% of direct labour expenses or PHP 25M a year; TESDA certification needed | deduction working figure | RA 12063 s.20 |
| Regional daily minimum wages by region, class and start date | wage table (seed, all unconfirmed) | <https://nwpc.dole.gov.ph/>, as read by the Open MSME law check (22 Dec 2026, second-agent corrected). Wage Order NCR-28 for Metro Manila. Other wage order names were not read and are left blank for the user. |

All statutory figures live in one file, `internal/ebet/params.go`. The wage table is data in the workspace, not
code, and every row is unconfirmed until a named person confirms it against its wage order.

## Install and run

```sh
go build -o tesda-dual-training-enterprise-based .
./tesda-dual-training-enterprise-based            # http://127.0.0.1:8080/
./tesda-dual-training-enterprise-based -addr 127.0.0.1:8137 -data ~/ebet.json
go test ./...
```

Go 1.25 or later, standard library only. The interface is embedded in the binary.

## Your data

Everything is in one JSON file (the `-data` path, printed at startup and shown in the interface). It holds
trainees' names, birth dates and pay. The file is written atomically with mode 0600, so only the user
account that runs the tool (and an administrator of the machine) can read it. An empty, cut-off or damaged
file is refused at start, never opened as empty. Exported filenames carry dates only, never a name. The tool
makes no outbound network call.

## Scope and accuracy: what it does NOT do

- **The monitoring CSV and the deduction figures are this tool's own working layout**, not a TESDA or BIR form.
  No prescribed field layout was sourced. Check against the current forms before filing. The layout lives only
  in `internal/ebet/report.go`.
- **The wage table is incomplete on purpose.** Where a region publishes a range, the tool does not know which
  class gets which amount. It holds a marker, and from that day the region answers "cannot check" until you
  add your class's rate. Rows marked "known to be in force on 22 Dec 2026" have no earlier start date, so
  earlier days have no rate. CAR, Caraga and Region III rates before January 2027 and the Negros provinces were
  not separately verified (the law check lists this as not settled). NCR-27 is on hold by court cases and is not
  entered. Wage orders after 22 December 2026 are not in the table.
- It does not price an upskilling trainee's overtime or compare their pay to their regular wage. It sets no
  amount for an apprentice's yearly increase. It does not decide which expenses count as "actual training
  expenses" under s.20. Allowances paid are counted only if you tick that box, and an upskilling trainee's
  wages are never counted.
- An amendment applies to every day, including days before it was recorded. When an amendment changes the type,
  wage area, class or allowance days, the allowance check names that revision. If the change took effect from a
  date, check the earlier days under the earlier revision's terms yourself. A daily rate over PHP 1,000,000 is refused as a typo.
- Minor limits are applied to every type. The Act states them in s.13(a), which is written for General EBET.
- A week is Monday to Sunday. The deduction uses calendar years. Ask your accountant if your taxable year is a
  fiscal year.
- It cannot see TESDA registration, certification, or anything you did not type in. It is not legal advice.

MIT licensed.
