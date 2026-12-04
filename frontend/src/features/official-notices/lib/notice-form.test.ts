import { describe, expect, it } from "vitest";

import {
  addDays,
  dueFromDays,
  noticeBody,
  noticeFormError,
  noticeStatus,
  servedOn,
  todayIstanbul,
  type NoticeForm,
} from "./notice-form";

const form: NoticeForm = {
  institution: " Örnek Vergi Dairesi ",
  subject: "Ödeme emri",
  delivered_on: "2026-12-01",
  due_on: "",
  note: "",
};

describe("notice dates", () => {
  it("counts the fifth day after delivery, over month and year ends", () => {
    expect(servedOn("2026-12-01")).toBe("2026-12-06");
    expect(servedOn("2026-12-28")).toBe("2027-01-02");
    expect(servedOn("2028-02-26")).toBe("2028-03-02");
    expect(servedOn("")).toBe("");
  });

  it("turns the period in the letter into a last day", () => {
    expect(dueFromDays("2026-12-01", "15")).toBe("2026-12-21");
    for (const bad of ["", " ", "0", "-3", "1.5", "366", "abc"])
      expect(dueFromDays("2026-12-01", bad)).toBe("");
    expect(addDays("01.12.2026", 1)).toBe("");
  });

  it("takes the day from Türkiye, not from UTC", () => {
    expect(todayIstanbul(new Date("2026-12-03T22:30:00Z"))).toBe("2026-12-04");
  });
});

describe("notice form", () => {
  it("accepts a notice without a last day", () => {
    expect(noticeFormError(form, "2026-12-04")).toBeNull();
    expect(noticeBody(form)).toEqual({
      institution: "Örnek Vergi Dairesi",
      subject: "Ödeme emri",
      delivered_on: "2026-12-01",
      due_on: "",
      note: "",
    });
  });

  it("names the first problem", () => {
    const err = (patch: Partial<NoticeForm>) =>
      noticeFormError({ ...form, ...patch }, "2026-12-04");
    expect(err({ institution: " " })).toBe("notices.error_institution");
    expect(err({ subject: "" })).toBe("notices.error_subject");
    expect(err({ delivered_on: "" })).toBe("notices.error_delivered_on");
    expect(err({ delivered_on: "2026-12-05" })).toBe("notices.error_future");
    expect(err({ due_on: "2026-11-30" })).toBe("notices.error_due_on");
  });
});

describe("notice status", () => {
  it("gets louder as the last day comes", () => {
    const tone = (days_left: number | null) => noticeStatus({ days_left }).tone;
    expect(tone(null)).toBe("neutral");
    expect(tone(8)).toBe("info");
    expect(tone(7)).toBe("warn");
    expect(tone(3)).toBe("danger");
    expect(noticeStatus({ days_left: 0 }).key).toBe("notices.status_today");
    expect(noticeStatus({ days_left: -2 })).toEqual({
      tone: "danger",
      key: "notices.status_late",
      count: 2,
    });
    expect(
      noticeStatus({ closed_at: "2026-12-01", days_left: null }).tone,
    ).toBe("ok");
  });
});
