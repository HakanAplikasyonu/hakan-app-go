import { describe, expect, it } from "vitest";

import {
  accountChangeInput,
  changeSummary,
  EMPTY_FORM,
  formProblem,
  undoable,
  type AccountChange,
  type AccountChangeLine,
} from "./account-change";

const line = (before: string, name = ""): AccountChangeLine => ({
  draft_uuid: "00000000-0000-0000-0000-000000000001",
  entry_no: 1,
  kind: "expense",
  line_no: 1,
  description: "",
  debit: "1.00",
  credit: "0.00",
  before,
  before_name: name,
  after: "770.02",
  applied: false,
});

describe("formProblem", () => {
  it("needs the current code's prefix, even with a text", () => {
    expect(formProblem(EMPTY_FORM)).toBe("prefix_required");
    expect(
      formProblem({
        ...EMPTY_FORM,
        prefix: " ",
        text: "akaryakıt",
        target: "770.02",
      }),
    ).toBe("prefix_required");
    expect(
      formProblem({ ...EMPTY_FORM, target: "770.02", prefix: "77%" }),
    ).toBe("prefix_invalid");
  });
  it("needs a dotted target code", () => {
    const form = { ...EMPTY_FORM, prefix: "770" };
    expect(formProblem(form)).toBe("target_required");
    expect(formProblem({ ...form, target: "yedi yüz" })).toBe("target_invalid");
    expect(formProblem({ ...form, target: " 770.02 " })).toBeNull();
  });
});

describe("accountChangeInput", () => {
  it("trims and leaves empty optional filters out", () => {
    expect(
      accountChangeInput("2026-10", {
        kind: "",
        prefix: " 770 ",
        text: "",
        target: " 770.02 ",
      }),
    ).toEqual({
      period: "2026-10",
      account_prefix: "770",
      target_account: "770.02",
    });
  });
  it("sends every filter given", () => {
    expect(
      accountChangeInput("2026-10", {
        kind: "expense",
        prefix: "770",
        text: " akaryakıt ",
        target: "770.02",
      }),
    ).toEqual({
      period: "2026-10",
      target_account: "770.02",
      kind: "expense",
      account_prefix: "770",
      text: "akaryakıt",
    });
  });
});

describe("changeSummary", () => {
  it("counts the lines per earlier code, most first", () => {
    expect(
      changeSummary([
        line("770.01", "Gider A"),
        line("760.01"),
        line("770.01", "Gider A"),
      ]),
    ).toEqual([
      { code: "770.01", name: "Gider A", count: 2 },
      { code: "760.01", name: "", count: 1 },
    ]);
  });
});

describe("undoable", () => {
  it("is the change marked undoable", () => {
    const c = (uuid: string, can: boolean) =>
      ({ uuid, undoable: can }) as AccountChange;
    expect(undoable([c("a", false), c("b", true)])?.uuid).toBe("b");
    expect(undoable([c("a", false)])).toBeNull();
    expect(undoable(undefined)).toBeNull();
  });
});
