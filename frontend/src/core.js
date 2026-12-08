// Dienstplan-Berechnung; läuft in der Oberfläche (window.AZ) und in Node (Tests).
(function (root, factory) {
  if (typeof module === "object" && module.exports) module.exports = factory();
  else root.AZ = factory();
})(typeof self !== "undefined" ? self : this, function () {
  "use strict";

  const MINDESTLOHN = { 2025: 12.82, 2026: 13.9, 2027: 14.6 };
  const WEEKDAYS = ["So", "Mo", "Di", "Mi", "Do", "Fr", "Sa"];
  const SINCE_START = "0000-01"; // Zeitraum gilt von Anfang an
  const CODES = { K: "Krank", U: "Urlaub", UU: "Unbezahlter Urlaub", F: "Feiertag", SA: "Stundenweise abwesend", SU: "Stundenweise Urlaub" };
  // Ausfallzeiten mit Lohnfortzahlung (EFZG, BUrlG): bezahlt wird die geplante Zeit, soweit nicht gearbeitet.
  const PAID_CODES = new Set(["K", "U", "F", "SU"]);

  const pad = (n) => String(n).padStart(2, "0");
  const monthKey = (year, month) => `${year}-${pad(month)}`;

  function minijobgrenze(year) {
    const ml = MINDESTLOHN[year];
    return ml ? Math.ceil((ml * 130) / 3) : null; // § 8 Abs. 1a SGB IV
  }

  function parseTime(hhmm) {
    const m = /^(\d{1,2}):(\d{2})$/.exec(hhmm || "");
    if (!m || +m[1] > 23 || +m[2] > 59) throw new Error(`Uhrzeit „${hhmm || ""}“ ist ungültig`);
    return +m[1] * 60 + +m[2];
  }
  const formatTime = (min) => `${Math.floor(min / 60)}:${pad(min % 60)}`;
  const formatDuration = (min) => `${Math.floor(min / 60)}:${pad(min % 60)} h`;
  const daysInMonth = (year, month) => new Date(Date.UTC(year, month, 0)).getUTCDate();
  const weekdayOf = (year, month, day) => new Date(Date.UTC(year, month - 1, day)).getUTCDay();

  // „Mo“, „montag“, 1 oder "1" → 1
  function weekdayIndex(d) {
    if (typeof d === "number") return d;
    const s = String(d).trim();
    if (/^\d$/.test(s)) return Number(s);
    return WEEKDAYS.findIndex((w) => w.toLowerCase() === s.slice(0, 2).toLowerCase());
  }

  // Ein Zeitraum: ab Monat `from` gelten diese Arbeitstage und Zeiten.
  function normalizePeriod(p) {
    const days = {};
    const add = (key, v) => {
      const wd = weekdayIndex(key);
      if (!(wd >= 0 && wd <= 6)) return;
      const val = typeof v === "string" ? { start: v } : v || {};
      days[wd] = { start: val.start || p.start || "", end: val.end || p.end || "" };
    };
    if (p.days && typeof p.days === "object") Object.entries(p.days).forEach(([k, v]) => add(k, v));
    else if (Array.isArray(p.weekdays)) p.weekdays.forEach((k) => add(k, null));
    return {
      from: /^\d{4}-\d{2}$/.test(p.from || "") ? p.from : SINCE_START,
      days,
      mode: p.mode === "fest" ? "fest" : "monat",
      monthHours: Number(p.monthHours) || 0,
      step: [15, 30, 60].includes(Number(p.step)) ? Number(p.step) : 30,
      wage: p.wage === null || p.wage === "" || p.wage === undefined ? null : Number(p.wage),
    };
  }

  // Akzeptiert auch das alte flache Format (eine Person = ein Zeitraum).
  function normalizePerson(raw, newId) {
    const periods = (Array.isArray(raw.periods) && raw.periods.length ? raw.periods : [raw]).map(normalizePeriod);
    const byFrom = new Map(periods.map((p) => [p.from, p]));
    return {
      id: raw.id || newId(),
      name: String(raw.name || "").trim(),
      persNr: String(raw.persNr || "").trim(),
      periods: [...byFrom.values()].sort((a, b) => a.from.localeCompare(b.from)),
    };
  }

  // Liefert eine Fehlermeldung oder "".
  function checkPeriod(p) {
    const days = Object.entries(p.days);
    if (!days.length) return "keine Arbeitstage";
    for (const [wd, d] of days) {
      try { parseTime(d.start); } catch (e) { return `Beginn am ${WEEKDAYS[wd]} fehlt`; }
      if (p.mode === "fest") {
        try { if (parseTime(d.end) <= parseTime(d.start)) return `Ende am ${WEEKDAYS[wd]} liegt vor dem Beginn`; }
        catch (e) { return `Ende am ${WEEKDAYS[wd]} fehlt`; }
      }
    }
    if (p.mode === "monat" && !(p.monthHours > 0)) return "Stunden pro Monat fehlen";
    if (p.wage !== null && !(p.wage >= 0)) return "Stundenlohn ungültig";
    return "";
  }

  function periodFor(person, year, month) {
    const key = monthKey(year, month);
    let found = null;
    for (const p of person.periods) if (p.from <= key) found = p;
    return found;
  }

  // Monatsstunden werden im Raster gleichmäßig verteilt, ohne Zufall:
  // alle Tage bekommen die Grundlänge, die übrigen Rasterschritte gehen gestreut auf einzelne Tage.
  function planMonth(period, year, month) {
    const dates = [];
    for (let d = 1; d <= daysInMonth(year, month); d++) {
      const wd = weekdayOf(year, month, d);
      if (period.days[wd]) dates.push({ day: d, weekday: wd });
    }
    const warnings = [];
    let lengths;
    if (period.mode === "fest") {
      lengths = dates.map(({ weekday }) => {
        const len = parseTime(period.days[weekday].end) - parseTime(period.days[weekday].start);
        if (len <= 0) throw new Error(`Ende am ${WEEKDAYS[weekday]} liegt vor dem Beginn`);
        return len;
      });
    } else {
      const step = period.step;
      const units = Math.round((period.monthHours * 60) / step);
      const n = dates.length;
      const base = n ? Math.floor(units / n) : 0;
      const extra = units - base * n;
      lengths = dates.map((_, i) => (base + Math.floor(((i + 1) * extra) / n) - Math.floor((i * extra) / n)) * step);
      if (n && units * step !== Math.round(period.monthHours * 60)) {
        warnings.push(`Monatsstunden passen nicht ins ${step}-Minuten-Raster, verteilt werden ${formatDuration(units * step)}`);
      }
      if (n && base === 0) warnings.push("Zu wenige Stunden für alle Arbeitstage, einige Tage bleiben leer");
    }
    const days = [];
    dates.forEach((d, i) => {
      if (!lengths[i]) return;
      const start = parseTime(period.days[d.weekday].start);
      const end = start + lengths[i];
      if (end >= 24 * 60) throw new Error(`Arbeitsende nach Mitternacht am ${d.day}.${month}.`);
      days.push({ ...d, start, end, minutes: lengths[i] });
    });
    return { days, totalMin: days.reduce((s, d) => s + d.minutes, 0), warnings };
  }

  // Plan und Ist eines Monats. Korrekturen ändern nur ihren Tag; die übrigen Tage werden nicht neu verteilt.
  function monthView(person, entries, year, month) {
    const period = periodFor(person, year, month);
    const res = { period, rows: [], planMin: 0, actualMin: 0, paidMin: 0, warnings: [], error: false };
    let plan = { days: [], totalMin: 0, warnings: [] };
    if (period) {
      try { plan = planMonth(period, year, month); }
      catch (e) { res.error = true; res.warnings.push(e.message); }
    }
    res.warnings.push(...plan.warnings);
    res.planMin = plan.totalMin;
    const byDay = new Map(plan.days.map((d) => [d.day, { day: d.day, weekday: d.weekday, plan: d }]));
    for (const [dayStr, e] of Object.entries(entries || {})) {
      const day = Number(dayStr);
      if (!(day >= 1 && day <= daysInMonth(year, month))) continue;
      const row = byDay.get(day) || { day, weekday: weekdayOf(year, month, day), plan: null };
      row.entry = e;
      byDay.set(day, row);
    }
    res.rows = [...byDay.values()].sort((a, b) => a.day - b.day).map((r) => {
      let actual = r.plan ? { start: r.plan.start, end: r.plan.end, minutes: r.plan.minutes } : null;
      if (r.entry) {
        actual = null;
        if (r.entry.start && r.entry.end) {
          const start = parseTime(r.entry.start), end = parseTime(r.entry.end);
          actual = { start, end, minutes: end - start - (r.entry.breakMinutes || 0) };
        }
      }
      const code = r.entry?.code || "";
      const worked = actual ? actual.minutes : 0;
      const paid = worked + (PAID_CODES.has(code) && r.plan ? Math.max(r.plan.minutes - (actual ? actual.end - actual.start : 0), 0) : 0);
      res.actualMin += worked;
      res.paidMin += paid;
      return {
        day: r.day, weekday: r.weekday, plan: r.plan, actual, paidMinutes: paid,
        breakMinutes: r.entry?.breakMinutes || 0, code, note: r.entry?.note || "", corrected: !!r.entry,
      };
    });
    return res;
  }

  // Eine Korrektur ohne Abweichung vom Plan ist keine Korrektur.
  function isNoop(entry, planDay) {
    if (entry.code || entry.note || entry.breakMinutes) return false;
    if (!planDay) return !entry.start && !entry.end;
    return entry.start === formatTime(planDay.start).padStart(5, "0") && entry.end === formatTime(planDay.end).padStart(5, "0");
  }

  return {
    MINDESTLOHN, WEEKDAYS, CODES, PAID_CODES, SINCE_START,
    minijobgrenze, parseTime, formatTime, formatDuration, monthKey, daysInMonth, weekdayOf, weekdayIndex,
    normalizePeriod, normalizePerson, checkPeriod, periodFor, planMonth, monthView, isNoop,
  };
});
