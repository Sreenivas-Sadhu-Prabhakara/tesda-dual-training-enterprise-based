/* EBET Programme Manager — the local interface.
 * Every rule and every figure is worked out in the Go package behind /api; this
 * file only draws the answers. Text goes in with textContent, never innerHTML. */
(function () {
  "use strict";

  function el(tag, cls, text) {
    var n = document.createElement(tag);
    if (cls) n.className = cls;
    if (text !== undefined && text !== null) n.textContent = String(text);
    return n;
  }
  function clear(n) { while (n.firstChild) n.removeChild(n.firstChild); }
  function byId(id) { return document.getElementById(id); }
  function val(id) { return byId(id).value; }
  function set(id, v) { byId(id).value = v === undefined || v === null ? "" : v; }
  function flash(msg, level) {
    var b = byId("flash");
    b.textContent = msg || "";
    if (level) b.setAttribute("data-level", level); else b.removeAttribute("data-level");
    b.hidden = !msg;
    if (msg) b.scrollIntoView({ block: "nearest" });
  }
  function fail(e) { flash(e && e.message ? e.message : String(e), "bad"); }
  function qs(p) {
    return "?" + Object.keys(p).map(function (k) { return encodeURIComponent(k) + "=" + encodeURIComponent(p[k]); }).join("&");
  }
  function api(method, path, body) {
    var o = { method: method, headers: {} };
    if (body !== undefined) { o.headers["Content-Type"] = "application/json"; o.body = JSON.stringify(body); }
    return fetch(path, o).then(function (r) {
      return r.json().then(function (p) {
        if (!r.ok) throw new Error((p && p.error) || ("the tool answered " + r.status));
        return p;
      });
    });
  }
  // Centavos are integers; split them without floating-point arithmetic.
  function php(c) {
    var neg = c < 0; if (neg) c = -c;
    var w = String(Math.floor(c / 100)).replace(/\B(?=(\d{3})+(?!\d))/g, ",");
    var f = String(c % 100); if (f.length < 2) f = "0" + f;
    return (neg ? "-" : "") + "PHP " + w + "." + f;
  }
  function hm(m) { var r = String(m % 60); return Math.floor(m / 60) + ":" + (r.length < 2 ? "0" + r : r); }
  function option(select, value, label) { var o = el("option", null, label); o.value = value; select.appendChild(o); return o; }
  function fillSelect(id, items, placeholder) {
    var s = byId(id), keep = s.value; clear(s);
    if (placeholder) option(s, "", placeholder);
    items.forEach(function (it) { option(s, it[0], it[1]); });
    if (items.some(function (it) { return it[0] === keep; })) s.value = keep;
  }
  function chip(text, tone) { return el("span", "chip" + (tone ? " " + tone : ""), text); }
  function table(headers, rows, numeric) {
    var wrap = el("div", "tablewrap"); wrap.tabIndex = 0;
    var t = el("table", "grid"), thead = el("thead"), tr = el("tr");
    headers.forEach(function (h, i) { tr.appendChild(el("th", numeric[i] ? "num" : null, h)); });
    thead.appendChild(tr); t.appendChild(thead);
    var tb = el("tbody");
    rows.forEach(function (r) {
      var row = el("tr", r.cls || null);
      r.cells.forEach(function (c, i) {
        var td = el("td", (numeric[i] ? "num" : "") + (r.bad && r.bad[i] ? " bad" : ""), c);
        td.setAttribute("data-label", headers[i]);
        row.appendChild(td);
      });
      tb.appendChild(row);
    });
    t.appendChild(tb); wrap.appendChild(t);
    return wrap;
  }

  var state = null;
  var TYPE = { general: "General EBET", apprenticeship: "Apprenticeship", upskilling: "Upskilling" };
  var TYPE_RULE = {
    general: "At most 6 months (s.4(f)); at most 8 hours a day (s.13(a)); the allowance covers transport, meals and agreed costs, with no minimum-wage percentage (s.13(a)).",
    apprenticeship: "Trainee at least 18 (s.4(a)); up to 3 years (s.11); allowance at least 75% of the applicable minimum wage, with a yearly increase in programmes over a year (s.13(b)); 8 hours a day, at most 2 hours overtime (s.13(b)); 6 days a week (implementing rules).",
    upskilling: "For employees: full wages and benefits of a regular employee (s.13(c)). This tool checks only the minimum-wage floor. Not counted in the 20% trainee cap (s.25)."
  };

  function agreementLabel(a) { return a.id + " · " + a.trainee + " · " + TYPE[a.type]; }
  function findAgreement(id) { return state.agreements.filter(function (a) { return a.id === id; })[0]; }
  function enterpriseName(id) { var e = state.enterprises.filter(function (x) { return x.id === id; })[0]; return e ? e.name : id; }

  function load() {
    return api("GET", "/api/state").then(function (s) {
      state = s;
      byId("data-file").textContent = s.dataFile;
      byId("data-file-full").textContent = s.dataFile;
      set("set-provider", s.provider);
      var ags = s.agreements.map(function (a) { return [a.id, agreementLabel(a)]; });
      ["att-agreement", "alw-agreement", "pay-agreement"].forEach(function (id) { fillSelect(id, ags, ags.length ? null : "— no agreement yet —"); });
      var ens = s.enterprises.map(function (e) { return [e.id, e.name]; });
      fillSelect("ag-enterprise", ens, "— choose —");
      fillSelect("hc-enterprise", ens, ens.length ? null : "— add an enterprise first —");
      var areas = s.regions.map(function (r) { return [r.code, r.label]; });
      fillSelect("ag-area", areas, "— choose —");
      var own = s.regions.filter(function (r) { return !r.follows; }).map(function (r) { return [r.code, r.label]; });
      fillSelect("wg-region", own, "— choose —");
      fillSelect("wg-filter", own, null);
      fillClasses();
      fillCompetencies();
      drawAgreements(); drawEnterprises(); drawAttendance(); drawPayments(); drawWages(); drawExpenses();
      defaults();
    });
  }

  function defaults() {
    var t = state.today;
    if (!val("check-to")) { set("check-from", t.slice(0, 8) + "01"); set("check-to", t); }
    if (!val("alw-to")) { set("alw-from", t.slice(0, 8) + "01"); set("alw-to", t); }
    if (!val("cl-year")) set("cl-year", t.slice(0, 4));
    // "Today" is taken from the tool each time the form is reset, never kept from when the page opened.
    if (!byId("att-supersedes").value) set("att-date", t);
    if (!byId("pay-supersedes").value && !val("pay-on")) set("pay-on", t);
    if (!val("hc-asof")) set("hc-asof", t);
    if (!val("exp-date")) set("exp-date", t);
  }

  /* ---------- tabs ---------- */
  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-tab]"));
  tabs.forEach(function (b) {
    b.addEventListener("click", function () {
      tabs.forEach(function (x) {
        var on = x === b; x.setAttribute("aria-pressed", on ? "true" : "false");
        byId("panel-" + x.getAttribute("data-tab")).hidden = !on;
      });
      flash("");
    });
  });

  /* ---------- programme check ---------- */
  byId("check-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var p = { from: val("check-from"), to: val("check-to") };
    api("GET", "/api/monitoring" + qs(p)).then(function (r) { drawReport(r, p); }).catch(fail);
  });

  function countBox(n, label, tone) {
    var c = el("div", "c" + (tone && n > 0 ? " " + tone : ""));
    c.appendChild(el("div", "n", n)); c.appendChild(el("div", "l", label));
    return c;
  }

  function allowanceTone(s) { return s === "paid" || s === "no-floor-paid" ? "ok" : (s === "short" || s === "no-floor-short" ? "bad" : "unknown"); }

  function drawReport(r, p) {
    var out = byId("check-out"); clear(out);
    if (r.draft) out.appendChild(el("p", "stamp", "DRAFT"));
    out.appendChild(el("p", "note", r.notice));
    var counts = el("div", "counts"), c = r.counts;
    counts.appendChild(countBox(c.Agreements, "agreements running"));
    counts.appendChild(countBox(c.Short, "allowance short", "red"));
    counts.appendChild(countBox(c.CannotCheck, "allowance cannot be checked", "amber"));
    counts.appendChild(countBox(c.NoAttendance, "with no attendance logged", "amber"));
    counts.appendChild(countBox(c.Breaches, "hour-limit breaches", "red"));
    counts.appendChild(countBox(c.Checks, "entries to check", "amber"));
    counts.appendChild(countBox(c.OverCap, "enterprises over the cap", "red"));
    counts.appendChild(countBox(c.CapUnknown, "cap cannot be checked", "amber"));
    out.appendChild(counts);
    if (!r.rows.length) out.appendChild(el("p", "empty", "No agreement runs in this period, so nothing was checked."));
    r.rows.forEach(function (row) {
      var a = row.agreement, al = row.allowance;
      var box = el("div", "verdict " + allowanceTone(al.status));
      box.appendChild(el("p", "v", a.id + " · " + a.trainee + " · " + TYPE[a.type]));
      box.appendChild(el("p", "sub", row.enterprise + " · " + a.qualification + " · " + a.start + " to " + a.end + (row.revisions > 1 ? " · amended " + (row.revisions - 1) + " time(s)" : "")));
      box.appendChild(el("p", "sub", "Allowance: " + al.headline));
      al.warnings.forEach(function (w) { box.appendChild(el("p", "sub", "Check: " + w)); });
      var h = row.hours.total;
      box.appendChild(el("p", "sub", "Hours to date — school " + hm(h.loggedSchool) + " of " + hm(h.planSchool) + " planned; plant " + hm(h.loggedPlant) + " of " + hm(h.planPlant) + " planned."));
      if (!row.attended) box.appendChild(el("p", "sub", "No attendance logged in this period: the hour limits were not checked."));
      if (row.violations.length) {
        var ul = el("ul");
        row.violations.forEach(function (v) {
          ul.appendChild(el("li", null, v.date + " — " + (v.kind === "breach" ? "BREACH: " : "check: ") + v.detail + " · " + v.rule.text + " (" + v.rule.source + ")"));
        });
        box.appendChild(ul);
      } else if (row.attended) {
        box.appendChild(el("p", "sub", "No hour-limit breach in the attendance logged for this period."));
      }
      out.appendChild(box);
    });
    out.appendChild(el("h3", "sub", "Trainee cap on " + r.to + " (RA 12063 s.25)"));
    if (!r.cap.length) out.appendChild(el("p", "empty", "No enterprise recorded, so the cap was not checked."));
    r.cap.forEach(function (cp) {
      var tone = cp.status === "within" ? "ok" : cp.status === "over" ? "bad" : cp.status === "none" ? "" : "unknown";
      var b = el("div", "verdict " + tone);
      b.appendChild(el("p", "v", cp.name));
      b.appendChild(el("p", "sub", cp.headline + (cp.upskilling ? " " + cp.upskilling + " upskilling trainee(s) are not counted." : "")));
      out.appendChild(b);
    });
    var link = el("a", "btn ghost", "Download the monitoring CSV");
    link.href = "/api/monitoring.csv" + qs(p);
    var row = el("div", "btnrow"); row.appendChild(link);
    var pr = el("button", "btn ghost", "Print"); pr.type = "button"; pr.addEventListener("click", function () { window.print(); });
    row.appendChild(pr);
    out.appendChild(row);
  }

  /* ---------- agreements ---------- */
  function fillClasses() {
    var area = val("ag-area"), region = area, s = byId("ag-class"), keep = s.value;
    state.regions.forEach(function (r) { if (r.code === area && r.follows) region = r.follows; });
    var classes = (state.classes[region] || []).map(function (c) { return [c, c]; });
    var isGeneral = val("ag-type") === "general";
    fillSelect("ag-class", classes, isGeneral ? "— none needed for General EBET —" : (classes.length ? "— choose —" : "— no class rate for this region: add one under Wage table —"));
    if (classes.some(function (c) { return c[0] === keep; })) s.value = keep;
  }
  // The class depends on the area: changing the area clears it rather than keeping a class from another region.
  byId("ag-area").addEventListener("change", function () { set("ag-class", ""); fillClasses(); });
  byId("ag-type").addEventListener("change", function () {
    byId("ag-type-rule").textContent = TYPE_RULE[val("ag-type")] || "";
    fillClasses();
  });
  byId("ag-legacy").addEventListener("change", function () { byId("ag-cert-field").hidden = !byId("ag-legacy").checked; });

  function resetAgreementForm() {
    byId("agreement-form").reset();
    set("ag-id", "");
    byId("ag-reason-field").hidden = true; byId("ag-cancel").hidden = true; byId("ag-cert-field").hidden = true;
    byId("ag-submit").textContent = "Register the agreement";
    byId("agreement-form-title").textContent = "Register an agreement";
    byId("ag-type-rule").textContent = "";
    fillClasses();
  }
  byId("ag-cancel").addEventListener("click", resetAgreementForm);

  function editAgreement(a) {
    set("ag-id", a.id); set("ag-trainee", a.trainee); set("ag-birth", a.birthDate); set("ag-enterprise", a.enterprise);
    set("ag-type", a.type); set("ag-qual", a.qualification); set("ag-ref", a.registrationRef); set("ag-start", a.start); set("ag-end", a.end);
    byId("ag-legacy").checked = a.legacyRA7686; byId("ag-cert-field").hidden = !a.legacyRA7686; set("ag-cert", a.certExpiry);
    set("ag-area", a.wageArea); fillClasses(); set("ag-class", a.wageClass); set("ag-days", a.allowanceDays);
    set("ag-rates", a.ratesText); set("ag-plan", a.planText); set("ag-reason", "");
    byId("ag-type-rule").textContent = TYPE_RULE[a.type];
    byId("ag-reason-field").hidden = false; byId("ag-cancel").hidden = false;
    byId("ag-submit").textContent = "Save as revision " + (a.rev + 1);
    byId("agreement-form-title").textContent = "Amend " + a.id;
    byId("agreement-form").scrollIntoView({ block: "start" });
  }

  byId("agreement-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var body = {
      id: val("ag-id"), reason: val("ag-reason"), trainee: val("ag-trainee"), birthDate: val("ag-birth"), enterprise: val("ag-enterprise"),
      type: val("ag-type"), qualification: val("ag-qual"), registrationRef: val("ag-ref"), start: val("ag-start"), end: val("ag-end"),
      legacyRA7686: byId("ag-legacy").checked, certExpiry: val("ag-cert"), wageArea: val("ag-area"), wageClass: val("ag-class"),
      allowanceDays: val("ag-days"), ratesText: val("ag-rates"), planText: val("ag-plan")
    };
    api("POST", "/api/agreement", body).then(function (r) {
      resetAgreementForm();
      return load().then(function () {
        flash("Saved " + r.agreement.id + " (revision " + r.agreement.rev + ")." + (r.warnings.length ? " Check: " + r.warnings.join(" · ") : ""), r.warnings.length ? "bad" : "ok");
      });
    }).catch(fail);
  });

  function drawAgreements() {
    var list = byId("agreement-list"); clear(list);
    byId("agreement-empty").hidden = state.agreements.length > 0;
    state.agreements.forEach(function (a) {
      var r = el("div", "record"), head = el("div", "head");
      head.appendChild(el("span", "what", a.id + " · " + a.trainee));
      head.appendChild(chip(TYPE[a.type], ""));
      if (a.legacyRA7686) head.appendChild(chip("RA 7686, cert to " + a.certExpiry, "amber"));
      r.appendChild(head);
      r.appendChild(el("div", "meta", enterpriseName(a.enterprise) + " · " + a.qualification + " · " + a.start + " to " + a.end +
        " · wage area " + a.wageArea + (a.wageClass ? " · " + a.wageClass : "") + " · revision " + a.rev + " of " + a.revisions + (a.reason ? " (" + a.reason + ")" : "")));
      r.appendChild(el("div", "meta", "Agreed daily: " + a.rates.map(function (s) { return php(s.daily) + " from " + s.from; }).join("; ")));
      var acts = el("div", "acts");
      var e = el("button", "mini", "Amend"); e.type = "button"; e.addEventListener("click", function () { editAgreement(a); });
      var h = el("button", "mini", "Hours map"); h.type = "button"; h.addEventListener("click", function () { showHours(a.id); });
      acts.appendChild(e); acts.appendChild(h); r.appendChild(acts);
      list.appendChild(r);
    });
  }

  function showHours(id) {
    api("GET", "/api/hours" + qs({ agreement: id })).then(function (m) {
      var out = byId("hours-out"); clear(out);
      out.appendChild(el("h3", "sub", "Competency hours for " + id + " — planned against logged, by site"));
      if (m.noPlan) out.appendChild(el("p", "note", "No competency plan is entered for this agreement: only the not-assigned line can fill."));
      var rows = m.lines.concat([m.total]).map(function (l, i) {
        var total = i === m.lines.length;
        return { cls: total ? "total" : null, bad: [false, false, l.overPlan, false, l.overPlan],
          cells: [l.code ? l.code + " " + l.title : l.title, hm(l.planSchool), hm(l.loggedSchool), hm(l.planPlant), hm(l.loggedPlant)] };
      });
      out.appendChild(table(["Competency", "School planned", "School logged", "Plant planned", "Plant logged"], rows, [false, true, true, true, true]));
      out.appendChild(el("p", "hint", "Planned split: " + m.total.schoolPercent + "% school. Logged figures in red are over the plan."));
      out.scrollIntoView({ block: "start" });
    }).catch(fail);
  }

  byId("enterprise-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    api("POST", "/api/enterprise", { name: val("en-name") }).then(function (e) { set("en-name", ""); return load().then(function () { flash("Added " + e.name + ".", "ok"); }); }).catch(fail);
  });
  byId("headcount-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    api("POST", "/api/headcount", { enterprise: val("hc-enterprise"), asOf: val("hc-asof"), regular: val("hc-regular"), supersedes: 0 })
      .then(function () { set("hc-regular", ""); return load().then(function () { flash("Headcount recorded.", "ok"); }); }).catch(fail);
  });

  function drawEnterprises() {
    var list = byId("enterprise-list"); clear(list);
    state.enterprises.forEach(function (e) {
      var r = el("div", "record");
      r.appendChild(el("div", "what", e.id + " · " + e.name));
      var hc = state.headcounts.filter(function (h) { return h.enterprise === e.id; }).map(function (h) {
        return h.regular + " regular as of " + h.asOf + (state.superseded.headcounts[h.seq] ? " (replaced)" : "");
      });
      r.appendChild(el("div", "meta", hc.length ? hc.join(" · ") : "No headcount recorded: the trainee cap cannot be checked."));
      list.appendChild(r);
    });
  }

  /* ---------- attendance ---------- */
  var attMode = "new";
  function fillCompetencies() {
    var a = findAgreement(val("att-agreement"));
    var comps = a ? a.plan.map(function (c) { return [c.code, c.code + " · " + c.title]; }) : [];
    fillSelect("att-comp", comps, "Not assigned to a competency");
  }
  byId("att-agreement").addEventListener("change", function () { set("att-comp", ""); fillCompetencies(); drawAttendance(); });

  function resetAtt() {
    attMode = "new"; set("att-supersedes", ""); set("att-hours", ""); set("att-note", "");
    byId("att-correcting").hidden = true; byId("att-cancel").hidden = true;
    byId("att-hours").required = true;
    byId("att-submit").textContent = "Log attendance";
    set("att-date", state.today);
  }
  byId("att-cancel").addEventListener("click", resetAtt);

  function startAtt(e, mode) {
    attMode = mode; set("att-supersedes", e.seq);
    set("att-date", e.date); set("att-site", e.site); set("att-hours", mode === "void" ? "" : hm(e.minutes)); set("att-comp", e.competency || "");
    byId("att-hours").required = mode !== "void";
    byId("att-correcting").hidden = false; byId("att-cancel").hidden = false;
    byId("att-correcting").textContent = mode === "void" ? "Cancelling entry " + e.seq + ": type the reason in Note." : "Correcting entry " + e.seq + ": the new entry replaces it, and both stay in the register.";
    byId("att-submit").textContent = mode === "void" ? "Cancel entry " + e.seq : "Record the correction";
    byId("att-form").scrollIntoView({ block: "start" });
  }

  byId("att-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var body = { agreement: val("att-agreement"), date: val("att-date"), site: val("att-site"), hours: val("att-hours"),
      competency: val("att-comp"), note: val("att-note"), supersedes: Number(val("att-supersedes")) || 0, void: attMode === "void" };
    api("POST", "/api/attendance", body).then(function (e) {
      resetAtt();
      return load().then(function () { flash("Entry " + e.seq + " recorded: " + e.date + ", " + e.site + ", " + hm(e.minutes) + ".", "ok"); });
    }).catch(fail);
  });

  function drawAttendance() {
    var list = byId("att-list"); clear(list);
    var id = val("att-agreement"), gone = state.superseded.attendance;
    var items = state.attendance.filter(function (e) { return e.agreement === id; }).reverse();
    if (!items.length) { list.appendChild(el("p", "empty", "Nothing logged for this agreement yet.")); return; }
    items.forEach(function (e) {
      var replaced = gone[e.seq];
      var r = el("div", "record" + (replaced || e.void ? " gone" : "")), head = el("div", "head");
      head.appendChild(el("span", "what", e.void ? "Cancels entry " + e.supersedes : e.date + " · " + (e.site === "plant" ? "plant" : "school") + " · " + hm(e.minutes)));
      if (e.competency) head.appendChild(chip(e.competency, ""));
      if (e.supersedes && !e.void) head.appendChild(chip("replaces " + e.supersedes, "amber"));
      if (replaced) head.appendChild(chip("replaced by " + replaced, "red"));
      r.appendChild(head);
      r.appendChild(el("div", "meta", "Entry " + e.seq + " · recorded " + e.recordedAt + (e.note ? " · " + e.note : "")));
      if (!replaced && !e.void) {
        var acts = el("div", "acts");
        var c = el("button", "mini", "Correct"); c.type = "button"; c.addEventListener("click", function () { startAtt(e, "correct"); });
        var v = el("button", "mini danger", "Cancel entry"); v.type = "button"; v.addEventListener("click", function () { startAtt(e, "void"); });
        acts.appendChild(c); acts.appendChild(v); r.appendChild(acts);
      }
      list.appendChild(r);
    });
  }

  /* ---------- allowance ---------- */
  byId("alw-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    api("GET", "/api/allowance" + qs({ agreement: val("alw-agreement"), from: val("alw-from"), to: val("alw-to") })).then(drawAllowance).catch(fail);
  });

  function drawAllowance(r) {
    var out = byId("alw-out"); clear(out);
    if (r.draft) out.appendChild(el("p", "stamp", "DRAFT"));
    var box = el("div", "verdict " + allowanceTone(r.status));
    box.appendChild(el("p", "v", r.headline));
    box.appendChild(el("p", "sub", r.rule.text + " (" + r.rule.source + ")"));
    var ul = el("ul");
    if (r.type !== "general") ul.appendChild(el("li", null, "Legal floor for these days: " + php(r.required) + (r.status === "cannot-check" ? " (incomplete — days without a rate are left out)" : "")));
    ul.appendChild(el("li", null, "Agreed for these days: " + php(r.agreed)));
    ul.appendChild(el("li", null, "Paid in pay periods inside these dates: " + php(r.paid)));
    r.draftReasons.forEach(function (d) { ul.appendChild(el("li", null, "DRAFT because " + d + " (confirm it under Wage table).")); });
    r.warnings.forEach(function (w) { ul.appendChild(el("li", null, w)); });
    box.appendChild(ul);
    out.appendChild(box);
    if (r.days.length) {
      var rows = r.days.map(function (d) {
        return { bad: [false, false, false, !!d.problem, false, false],
          cells: [d.date, hm(d.schoolMinutes) + " / " + hm(d.plantMinutes), hm(d.countedMinutes) + (d.overtimeMinutes ? " (" + hm(d.overtimeMinutes) + " OT)" : ""),
            r.type === "general" ? "n/a" : (d.problem ? "no rate" : php(d.minWage) + (d.wageOrder ? " · " + d.wageOrder : "") + (d.confirmed ? "" : " · unconfirmed")),
            r.type === "general" ? "n/a" : php(d.floor), php(d.agreed)] };
      });
      out.appendChild(table(["Day", "School / plant", "Counted", "Minimum wage", "Floor", "Agreed"], rows, [false, true, true, false, true, true]));
      r.days.forEach(function (d) { if (d.problem) out.appendChild(el("p", "note", d.date + ": " + d.problem)); });
    }
    if (r.straddling.length) {
      out.appendChild(el("p", "note", "Not counted, because their pay period runs past these dates: " +
        r.straddling.map(function (p) { return php(p.amount) + " for " + p.periodFrom + " to " + p.periodTo; }).join("; ")));
    }
    var how = el("details", "assumptions"); how.appendChild(el("summary", null, "How this was worked out"));
    r.method.forEach(function (m) { how.appendChild(el("p", null, m)); });
    out.appendChild(how);
  }

  var payMode = "new";
  function resetPay() {
    payMode = "new"; set("pay-supersedes", ""); set("pay-amount", ""); set("pay-ref", "");
    byId("pay-correcting").hidden = true; byId("pay-cancel").hidden = true; byId("pay-amount").required = true;
    byId("pay-submit").textContent = "Record payment"; set("pay-on", state.today);
  }
  byId("pay-cancel").addEventListener("click", resetPay);
  function startPay(p, mode) {
    payMode = mode; set("pay-supersedes", p.seq); set("pay-agreement", p.agreement);
    set("pay-from", p.periodFrom); set("pay-to", p.periodTo); set("pay-on", p.paidOn);
    // php() adds a prefix; the form takes the bare 1,234.50 the parser reads back.
    set("pay-amount", mode === "void" ? "" : php(p.amount).replace("PHP ", "")); set("pay-ref", "");
    byId("pay-amount").required = mode !== "void";
    byId("pay-correcting").hidden = false; byId("pay-cancel").hidden = false;
    byId("pay-correcting").textContent = mode === "void" ? "Cancelling payment " + p.seq + ": give the reason as the reference." : "Correcting payment " + p.seq + ": the new entry replaces it; both stay listed.";
    byId("pay-submit").textContent = mode === "void" ? "Cancel payment " + p.seq : "Record the correction";
  }
  byId("pay-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    api("POST", "/api/payment", { agreement: val("pay-agreement"), periodFrom: val("pay-from"), periodTo: val("pay-to"), amount: val("pay-amount"),
      paidOn: val("pay-on"), reference: val("pay-ref"), supersedes: Number(val("pay-supersedes")) || 0, void: payMode === "void" })
      .then(function (p) { resetPay(); return load().then(function () { flash("Payment " + p.seq + " recorded.", "ok"); }); }).catch(fail);
  });
  function drawPayments() {
    var list = byId("pay-list"); clear(list);
    var gone = state.superseded.payments;
    state.payments.slice().reverse().forEach(function (p) {
      var replaced = gone[p.seq];
      var r = el("div", "record" + (replaced || p.void ? " gone" : "")), head = el("div", "head");
      head.appendChild(el("span", "what", p.void ? "Cancels payment " + p.supersedes : php(p.amount) + " · " + p.agreement));
      if (replaced) head.appendChild(chip("replaced by " + replaced, "red"));
      if (p.supersedes && !p.void) head.appendChild(chip("replaces " + p.supersedes, "amber"));
      r.appendChild(head);
      r.appendChild(el("div", "meta", "Payment " + p.seq + " · period " + p.periodFrom + " to " + p.periodTo + " · paid " + p.paidOn + (p.reference ? " · " + p.reference : "") + " · recorded " + p.recordedAt));
      if (!replaced && !p.void) {
        var acts = el("div", "acts");
        var c = el("button", "mini", "Correct"); c.type = "button"; c.addEventListener("click", function () { startPay(p, "correct"); });
        var v = el("button", "mini danger", "Cancel payment"); v.type = "button"; v.addEventListener("click", function () { startPay(p, "void"); });
        acts.appendChild(c); acts.appendChild(v); r.appendChild(acts);
      }
      list.appendChild(r);
    });
  }

  /* ---------- wage table ---------- */
  byId("wg-filter").addEventListener("change", drawWages);
  byId("wg-region").addEventListener("change", function () {
    var dl = byId("wg-classes"); clear(dl);
    (state.classes[val("wg-region")] || []).forEach(function (c) { option(dl, c, c); });
  });
  function resetWage() {
    byId("wage-form").reset(); set("wg-supersedes", "");
    byId("wg-cancel").hidden = true; byId("wg-submit").textContent = "Add the rate"; byId("wg-form-title").textContent = "Add a rate";
  }
  byId("wg-cancel").addEventListener("click", resetWage);
  function drawWages() {
    var list = byId("wage-list"); clear(list);
    var region = val("wg-filter");
    state.wages.filter(function (w) { return w.region === region; }).forEach(function (w) {
      var marker = w.class === "*";
      var r = el("div", "record" + (w.supersededBy ? " gone" : "")), head = el("div", "head");
      head.appendChild(el("span", "what", marker ? "New wage order from " + w.from + " · " + w.range : php(w.daily) + " a day · " + w.class));
      if (w.supersededBy) head.appendChild(chip("replaced by row " + w.supersededBy, "red"));
      else if (marker) head.appendChild(chip("no class amounts here", "amber"));
      else if (w.confirmedBy) head.appendChild(chip("confirmed by " + w.confirmedBy, "green"));
      else head.appendChild(chip("unconfirmed", "amber"));
      r.appendChild(head);
      r.appendChild(el("div", "meta", "Row " + w.seq + (marker ? "" : " · from " + w.from) + " · wage order: " + (w.wageOrder || "not named — correct the row with its name") + " · source: " + (w.source || "—") + " · " + w.recordedBy));
      if (w.note) r.appendChild(el("div", "meta", w.note));
      if (!w.supersededBy) {
        var acts = el("div", "acts");
        if (!marker) {
          var c = el("button", "mini", "Correct"); c.type = "button";
          c.addEventListener("click", function () {
            set("wg-supersedes", w.seq); set("wg-region", w.region); set("wg-class", w.class); set("wg-from", w.from);
            set("wg-daily", php(w.daily).replace("PHP ", "")); set("wg-order", w.wageOrder); set("wg-source", "");
            byId("wg-cancel").hidden = false; byId("wg-submit").textContent = "Replace row " + w.seq; byId("wg-form-title").textContent = "Correct row " + w.seq;
            byId("wage-form").scrollIntoView({ block: "start" });
          });
          acts.appendChild(c);
          if (!w.confirmedBy) {
            var k = el("button", "mini", "Confirm against the wage order"); k.type = "button";
            k.addEventListener("click", function () {
              if (!val("wg-by").trim()) { flash("Type your name in 'Your name' below, then confirm.", "bad"); byId("wg-by").focus(); return; }
              api("POST", "/api/wage/confirm", { seq: w.seq, by: val("wg-by") }).then(function () { return load().then(function () { flash("Row " + w.seq + " confirmed.", "ok"); }); }).catch(fail);
            });
            acts.appendChild(k);
          }
        } else {
          var add = el("button", "mini", "Add a class rate from this order"); add.type = "button";
          add.addEventListener("click", function () { resetWage(); set("wg-region", w.region); set("wg-from", w.from); byId("wage-form").scrollIntoView({ block: "start" }); });
          acts.appendChild(add);
        }
        r.appendChild(acts);
      }
      list.appendChild(r);
    });
    if (!list.firstChild) list.appendChild(el("p", "empty", "No rows for this region: an allowance here cannot be checked until you add one."));
  }
  byId("wage-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    api("POST", "/api/wage", { region: val("wg-region"), class: val("wg-class"), from: val("wg-from"), daily: val("wg-daily"), wageOrder: val("wg-order"),
      source: val("wg-source"), note: "", supersedes: Number(val("wg-supersedes")) || 0, by: val("wg-by") })
      .then(function (w) { var by = val("wg-by"); resetWage(); set("wg-by", by); set("wg-filter", w.region); return load().then(function () { flash("Row " + w.seq + " added. It is unconfirmed until someone confirms it.", "ok"); }); }).catch(fail);
  });

  /* ---------- incentive and data ---------- */
  byId("claim-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    api("GET", "/api/claim" + qs({ year: val("cl-year"), directLabor: val("cl-dle"), allowances: byId("cl-allow").checked ? "1" : "0" })).then(function (c) {
      var out = byId("claim-out"); clear(out);
      out.appendChild(el("p", "note", c.notice));
      var box = el("div", "verdict " + (c.expenses ? "ok" : "unknown"));
      box.appendChild(el("p", "v", c.headline));
      box.appendChild(el("p", "sub", c.rule.text + " (" + c.rule.source + ")"));
      var ul = el("ul");
      ul.appendChild(el("li", null, "Training expenses counted: " + php(c.expenses)));
      ul.appendChild(el("li", null, "Additional deduction before the cap: " + php(c.additional)));
      ul.appendChild(el("li", null, "Cap: " + php(c.cap) + " — " + c.capReason));
      ul.appendChild(el("li", null, c.rounding));
      c.conditions.forEach(function (x) { ul.appendChild(el("li", null, x)); });
      box.appendChild(ul); out.appendChild(box);
      if (c.lines.length) {
        out.appendChild(table(["Date", "What", "Amount", "Rate", "Counted"], c.lines.map(function (l) {
          return { cells: [l.date, l.what, php(l.amount), l.counted ? l.percent + "%" : "—", l.counted ? "yes" : "no: " + l.why] };
        }), [false, false, true, true, false]));
      }
    }).catch(fail);
  });

  var expMode = "new";
  function resetExp() {
    expMode = "new"; set("exp-supersedes", ""); set("exp-amount", ""); set("exp-cat", ""); set("exp-note", "");
    byId("exp-cancel").hidden = true; byId("exp-amount").required = true; byId("exp-submit").textContent = "Record expense"; set("exp-date", state.today);
  }
  byId("exp-cancel").addEventListener("click", resetExp);
  byId("exp-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    api("POST", "/api/expense", { date: val("exp-date"), category: val("exp-cat"), amount: val("exp-amount"), note: val("exp-note"),
      supersedes: Number(val("exp-supersedes")) || 0, void: expMode === "void" })
      .then(function (x) { resetExp(); return load().then(function () { flash("Expense " + x.seq + " recorded.", "ok"); }); }).catch(fail);
  });
  function drawExpenses() {
    var list = byId("exp-list"); clear(list);
    var gone = state.superseded.expenses;
    state.expenses.slice().reverse().forEach(function (x) {
      var replaced = gone[x.seq];
      var r = el("div", "record" + (replaced || x.void ? " gone" : ""));
      var head = el("div", "head");
      head.appendChild(el("span", "what", x.void ? "Cancels expense " + x.supersedes : x.date + " · " + x.category + " · " + php(x.amount)));
      if (replaced) head.appendChild(chip("replaced by " + replaced, "red"));
      r.appendChild(head);
      r.appendChild(el("div", "meta", "Expense " + x.seq + " · recorded " + x.recordedAt + (x.note ? " · " + x.note : "")));
      if (!replaced && !x.void) {
        var acts = el("div", "acts");
        var c = el("button", "mini", "Correct"); c.type = "button";
        c.addEventListener("click", function () { expMode = "correct"; set("exp-supersedes", x.seq); set("exp-date", x.date); set("exp-cat", x.category); set("exp-amount", php(x.amount).replace("PHP ", "")); byId("exp-cancel").hidden = false; byId("exp-submit").textContent = "Replace expense " + x.seq; });
        var v = el("button", "mini danger", "Cancel expense"); v.type = "button";
        v.addEventListener("click", function () { expMode = "void"; set("exp-supersedes", x.seq); set("exp-date", x.date); set("exp-cat", x.category); set("exp-amount", ""); byId("exp-amount").required = false; byId("exp-cancel").hidden = false; byId("exp-submit").textContent = "Cancel expense " + x.seq + " (reason in Note)"; });
        acts.appendChild(c); acts.appendChild(v); r.appendChild(acts);
      }
      list.appendChild(r);
    });
  }

  byId("settings-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    api("PUT", "/api/settings", { provider: val("set-provider") }).then(function () { flash("Saved.", "ok"); }).catch(fail);
  });

  load().catch(fail);
})();
