import { describe, expect, it } from "vitest";

import en from "@/locales/en/office.json";
import tr from "@/locales/tr/office.json";

import {
  daysLeftLabel,
  exitCodeLabel,
  noticeApiErrorKey,
  noticeBody,
  noticeFormError,
  noticeStatusKey,
  noticeTone,
  SGK_HIRE_RULES,
  SGK_NOTICE_TONE,
  todayIstanbul,
  type NoticeForm,
} from "./sgk-notices";

const EMP = "11111111-1111-4111-8111-111111111111";

function form(over: Partial<NoticeForm> = {}): NoticeForm {
  return {
    employee_uuid: EMP,
    kind: "hire",
    event_date: "",
    hire_rule: "standard",
    exit_code: "",
    filed: false,
    filed_at: "",
    note: "",
    ...over,
  };
}

const has = (key: string) => {
  const k = key.replace(/^office\./, "");
  return k in tr && k in en;
};

describe("sgk notices", () => {
  it("maps every status to a tone and a text in both languages", () => {
    for (const s of Object.keys(SGK_NOTICE_TONE)) {
      expect(has(noticeStatusKey(s))).toBe(true);
    }
    expect(noticeStatusKey("weird")).toBe("office.sgk_notices.status_pending");
    expect(noticeTone("overdue")).toBe("danger");
    expect(noticeTone("filed")).toBe("ok");
    expect(noticeTone("weird")).toBe("info");
    for (const r of SGK_HIRE_RULES) {
      expect(has(`office.sgk_notices.rule_${r}`)).toBe(true);
    }
  });

  it("says how many days are left or late", () => {
    expect(daysLeftLabel(null)).toBeNull();
    expect(daysLeftLabel(undefined)).toBeNull();
    expect(daysLeftLabel(0)).toEqual({
      key: "office.sgk_notices.due_today",
      count: 0,
    });
    expect(daysLeftLabel(3)).toEqual({
      key: "office.sgk_notices.days_left",
      count: 3,
    });
    expect(daysLeftLabel(-2)).toEqual({
      key: "office.sgk_notices.days_late",
      count: 2,
    });
    for (const d of [0, 1, -1]) {
      expect(has(daysLeftLabel(d)!.key)).toBe(true);
    }
  });

  it("checks the form", () => {
    const today = "2026-12-02";
    expect(noticeFormError(form(), today)).toBeNull();
    expect(noticeFormError(form({ employee_uuid: "" }), today)).toBe(
      "office.sgk_notices.error_employee",
    );
    expect(noticeFormError(form({ kind: "exit" }), today)).toBe(
      "office.sgk_notices.error_exit_code",
    );
    expect(
      noticeFormError(form({ kind: "exit", exit_code: "03" }), today),
    ).toBeNull();
    expect(noticeFormError(form({ filed: true }), today)).toBe(
      "office.sgk_notices.error_filed_at",
    );
    expect(
      noticeFormError(form({ filed: true, filed_at: "2026-12-03" }), today),
    ).toBe("office.sgk_notices.error_future");
    expect(noticeFormError(form({ note: "x".repeat(501) }), today)).toBe(
      "office.sgk_notices.error_note",
    );
    for (const k of [
      "error_employee",
      "error_exit_code",
      "error_filed_at",
      "error_future",
      "error_note",
    ]) {
      expect(has(`office.sgk_notices.${k}`)).toBe(true);
    }
  });

  it("sends only the fields of the kind", () => {
    expect(noticeBody(form({ hire_rule: "same_day" }))).toEqual({
      employee_uuid: EMP,
      kind: "hire",
      hire_rule: "same_day",
    });
    expect(
      noticeBody(
        form({
          kind: "exit",
          exit_code: "03",
          event_date: "2026-11-20",
          filed: true,
          filed_at: "2026-11-25",
          note: "  istifa  ",
        }),
      ),
    ).toEqual({
      employee_uuid: EMP,
      kind: "exit",
      event_date: "2026-11-20",
      exit_code: "03",
      filed_at: "2026-11-25",
      note: "istifa",
    });
    // "Verildi" seçilmediyse tarih gitmez.
    expect(noticeBody(form({ filed_at: "2026-11-25" }))).not.toHaveProperty(
      "filed_at",
    );
  });

  it("labels codes, the day and API errors", () => {
    expect(exitCodeLabel("03", "İstifa")).toBe("03 · İstifa");
    expect(exitCodeLabel("03")).toBe("03");
    // 1 Aralık 22:30 UTC İstanbul'da 2 Aralık.
    expect(todayIstanbul(new Date("2026-12-01T22:30:00Z"))).toBe("2026-12-02");
    expect(noticeApiErrorKey("SGK_NOTICE_EXISTS")).toBe(
      "office.sgk_notices.api_exists",
    );
    expect(noticeApiErrorKey("OTHER")).toBeNull();
    for (const c of ["SGK_NOTICE_EXISTS", "VALIDATION_ERROR", "NOT_FOUND"]) {
      expect(has(noticeApiErrorKey(c)!)).toBe(true);
    }
  });
});
