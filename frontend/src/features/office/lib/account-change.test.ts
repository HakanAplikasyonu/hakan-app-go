import { describe, expect, it } from "vitest";

import {
  accountChangeHref,
  accountChangeInput,
  accountChangeOutcome,
  assistantMessage,
  changeSummary,
  EMPTY_FORM,
  formFromChange,
  formProblem,
  undoable,
  withChoice,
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

// #1154 dilim 2: a sentence in the Co-pilot becomes a proposal or a question.
const ENG = "eeeeeeee-0000-0000-0000-000000000001";
const CHANGE = "cccccccc-0000-0000-0000-000000000002";

describe("accountChangeOutcome", () => {
  it("prefers the recorded proposal, else the question", () => {
    const proposed = {
      code: "ACCOUNT_CHANGE_PROPOSED",
      engagement_uuid: ENG,
      change_uuid: CHANGE,
    };
    const question = {
      code: "ACCOUNT_CHANGE_QUESTION",
      question: "PREFIX_NEEDED",
    };
    const msg = { code: "ASSISTANT_MESSAGE", text: " Hangi kod? " };
    expect(accountChangeOutcome([msg, question, proposed])).toBe(proposed);
    expect(accountChangeOutcome([msg, question])).toBe(question);
    expect(accountChangeOutcome([msg])).toBeNull();
    expect(accountChangeOutcome(undefined)).toBeNull();
    expect(assistantMessage([question, msg])).toBe("Hangi kod?");
    expect(assistantMessage([question])).toBe("");
  });
});

describe("accountChangeHref", () => {
  it("opens the proposal in the panel of its taxpayer and period", () => {
    const href = accountChangeHref(
      "/t/demo/journals/preview",
      {
        code: "ACCOUNT_CHANGE_PROPOSED",
        engagement_uuid: ENG,
        period: "2026-10",
        change_uuid: CHANGE,
      },
      "taxpayer",
    );
    expect(href).toBe(
      `/t/demo/journals/preview?taxpayer=${ENG}&period=2026-10&panel=account-change&change=${CHANGE}`,
    );
  });

  it("is null for a question or a proposal without its ids", () => {
    expect(
      accountChangeHref(
        "/p",
        { code: "ACCOUNT_CHANGE_QUESTION", engagement_uuid: ENG },
        "taxpayer",
      ),
    ).toBeNull();
    expect(
      accountChangeHref(
        "/p",
        { code: "ACCOUNT_CHANGE_PROPOSED", engagement_uuid: ENG },
        "taxpayer",
      ),
    ).toBeNull();
  });
});

describe("formFromChange", () => {
  it("fills the form from the proposal's filter", () => {
    const c = {
      filter: {
        period: "2026-10",
        kind: "expense",
        account_prefix: "770",
        text: "kırtasiye",
      },
      target_account: "760.01",
    } as AccountChange;
    expect(formFromChange(c)).toEqual({
      kind: "expense",
      prefix: "770",
      text: "kırtasiye",
      target: "760.01",
    });
    const bare = {
      filter: { period: "2026-10", kind: "unknown" },
      target_account: "760.01",
    } as unknown as AccountChange;
    expect(formFromChange(bare)).toEqual({
      kind: "",
      prefix: "",
      text: "",
      target: "760.01",
    });
  });
});

describe("withChoice", () => {
  it("adds the picked option to the sentence", () => {
    expect(withChoice(" 770'leri kırtasiyeye al ", "760.01 KIRTASİYE")).toBe(
      "770'leri kırtasiyeye al (760.01 KIRTASİYE)",
    );
    expect(withChoice("", "770")).toBe("770");
    expect(withChoice("cümle", " ")).toBe("cümle");
  });
});
