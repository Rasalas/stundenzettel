const test = require("node:test");
const assert = require("node:assert/strict");
const AZ = require("./src/core.js");

let n = 0;
const id = () => `id${n++}`;
const erika = AZ.normalizePerson({ name: "E", weekdays: ["Mo", "Di", "Mi", "Do"], start: "09:00", mode: "monat", monthHours: 37, step: 60 }, id);

test("altes flaches Format wird zu einem Zeitraum von Anfang an", () => {
  assert.equal(erika.periods.length, 1);
  assert.equal(erika.periods[0].from, AZ.SINCE_START);
  assert.deepEqual(Object.keys(erika.periods[0].days), ["1", "2", "3", "4"]);
  assert.equal(erika.periods[0].days[1].start, "09:00");
});

test("Tage als Objekt mit eigenem Beginn je Wochentag", () => {
  const p = AZ.normalizePeriod({ days: { Di: "06:30", Sa: "08:00", "0": { start: "08:00" } }, monthHours: 37 });
  assert.deepEqual(p.days, { 0: { start: "08:00", end: "" }, 2: { start: "06:30", end: "" }, 6: { start: "08:00", end: "" } });
  const { days } = AZ.planMonth(p, 2027, 1);
  assert.equal(days.find((d) => d.weekday === 6).start, 8 * 60);
  assert.equal(days.find((d) => d.weekday === 2).start, 6 * 60 + 30);
});

test("Monatsstunden werden exakt und im Raster verteilt", () => {
  for (let m = 1; m <= 12; m++) {
    const { days, totalMin } = AZ.planMonth(erika.periods[0], 2027, m);
    assert.equal(totalMin, 37 * 60, `Monat ${m}`);
    days.forEach((d) => assert.equal(d.end % 60, 0));
    const lens = days.map((d) => d.minutes);
    assert.ok(Math.max(...lens) - Math.min(...lens) <= 60);
  }
});

test("feste Zeiten je Wochentag", () => {
  const p = AZ.normalizePeriod({ mode: "fest", days: { Mo: { start: "09:00", end: "11:30" }, Fr: { start: "10:00", end: "11:00" } } });
  const { days, totalMin } = AZ.planMonth(p, 2027, 2);
  assert.equal(days.length, 8);
  assert.equal(totalMin, 4 * 150 + 4 * 60);
  assert.equal(AZ.checkPeriod({ ...p, days: { 1: { start: "09:00", end: "08:00" } } }), "Ende am Mo liegt vor dem Beginn");
});

test("Zeitraum ab einem Monat", () => {
  const p = AZ.normalizePerson({ name: "R", periods: [
    { from: "2027-04", weekdays: [1], start: "09:00", monthHours: 40 },
    { weekdays: [1], start: "09:00", monthHours: 37 },
  ] }, id);
  assert.deepEqual(p.periods.map((x) => x.from), [AZ.SINCE_START, "2027-04"]);
  assert.equal(AZ.periodFor(p, 2027, 3).monthHours, 37);
  assert.equal(AZ.periodFor(p, 2027, 4).monthHours, 40);
  assert.equal(AZ.periodFor(p, 2028, 1).monthHours, 40);
  const later = AZ.normalizePerson({ name: "S", periods: [{ from: "2027-06", weekdays: [1], start: "09:00", monthHours: 10 }] }, id);
  assert.equal(AZ.periodFor(later, 2027, 5), null);
  assert.equal(AZ.monthView(later, {}, 2027, 5).rows.length, 0);
});

test("Korrekturen ändern nur ihren Tag", () => {
  // März 2027: Mo 1. ist der erste Arbeitstag
  const plain = AZ.monthView(erika, {}, 2027, 3);
  const entries = {
    1: { start: "09:00", end: "12:30", code: "", note: "Flaschen" },
    2: { start: "", end: "", code: "K", note: "" },
    6: { start: "10:00", end: "11:00", code: "", note: "Samstag eingesprungen" },
  };
  const v = AZ.monthView(erika, entries, 2027, 3);
  assert.equal(v.planMin, plain.planMin);
  const r1 = v.rows.find((r) => r.day === 1), r2 = v.rows.find((r) => r.day === 2), r6 = v.rows.find((r) => r.day === 6);
  assert.equal(r1.actual.minutes, 210);
  assert.equal(r1.note, "Flaschen");
  assert.equal(r2.actual, null);
  assert.equal(r2.code, "K");
  assert.equal(r6.plan, null);
  assert.equal(r6.actual.minutes, 60);
  const others = v.rows.filter((r) => ![1, 2, 6].includes(r.day));
  others.forEach((r) => assert.deepEqual(r.actual.minutes, r.plan.minutes));
  assert.equal(v.actualMin, plain.planMin - plain.rows[0].plan.minutes - plain.rows[1].plan.minutes + 210 + 60);
});

test("Krank, Urlaub, Feiertag werden mit der geplanten Zeit bezahlt", () => {
  const plain = AZ.monthView(erika, {}, 2027, 3);
  const planOf = (d) => plain.rows.find((r) => r.day === d).plan.minutes;
  const v = AZ.monthView(erika, {
    1: { start: "", end: "", code: "K", note: "" },
    2: { start: "", end: "", code: "U", note: "" },
    3: { start: "", end: "", code: "UU", note: "" },
    4: { start: "09:00", end: "10:00", code: "SU", note: "" },
  }, 2027, 3);
  assert.equal(v.actualMin, plain.actualMin - planOf(1) - planOf(2) - planOf(3) - planOf(4) + 60);
  assert.equal(v.paidMin, plain.paidMin - planOf(3)); // nur unbezahlter Urlaub fehlt
  assert.equal(plain.paidMin, plain.actualMin);
});

test("Korrektur gleich Plan ist keine Korrektur", () => {
  const day = { start: 9 * 60, end: 11 * 60 };
  assert.equal(AZ.isNoop({ start: "09:00", end: "11:00", code: "", note: "" }, day), true);
  assert.equal(AZ.isNoop({ start: "09:00", end: "11:30", code: "", note: "" }, day), false);
  assert.equal(AZ.isNoop({ start: "09:00", end: "11:00", code: "", note: "x" }, day), false);
  assert.equal(AZ.isNoop({ start: "", end: "", code: "", note: "" }, null), true);
});

test("Minijobgrenze", () => {
  assert.equal(AZ.minijobgrenze(2025), 556);
  assert.equal(AZ.minijobgrenze(2026), 603);
  assert.equal(AZ.minijobgrenze(2027), 633);
  assert.equal(AZ.minijobgrenze(2030), null);
});

test("nur eingetragene Pausen kürzen Ist und Bezahlzeit, nicht den Plan", () => {
  const p = AZ.normalizePerson({ name: "Test", mode: "fest", days: { Fr: { start: "08:00", end: "16:00" } } }, id);
  const old = AZ.monthView(p, {8: {start: "08:00", end: "16:00", note: "30 Min Pause"}}, 2027, 1);
  assert.equal(old.actualMin, 2400);
  const entry = {start: "08:00", end: "16:00", breakMinutes: 30};
  const v = AZ.monthView(p, {8: entry}, 2027, 1);
  const row = v.rows.find(r => r.day === 8);
  assert.deepEqual(row.actual, {start: 480, end: 960, minutes: 450});
  assert.equal(v.planMin, 2400);
  assert.equal(v.actualMin, 2370);
  assert.equal(v.paidMin, 2370);
  assert.equal(AZ.isNoop(entry, row.plan), false);
  assert.equal(AZ.isNoop({...entry, breakMinutes: 0}, row.plan), true);
  const absence = AZ.monthView(p, {8: {...entry, end: "14:00", code: "SU"}}, 2027, 1).rows.find(r => r.day === 8);
  assert.equal(absence.paidMinutes, 450); // 5:30 Arbeit + 2:00 Urlaub, keine Rückerstattung der Pause
});
