import { describe, expect, it } from "vitest";

import { feedHref } from "./feed-href";

const eng = "11111111-2222-4333-8444-555555555555";
const task = "66666666-7777-4888-9999-aaaaaaaaaaaa";

describe("feedHref", () => {
  it("opens the taxpayer's inbox for a receipt", () => {
    expect(
      feedHref("demo", {
        kind: "receipt",
        engagement_uuid: eng,
        task_uuid: null,
      }),
    ).toBe(`/t/demo/engagements/${eng}/review?view=inbox`);
  });

  it("opens the taxpayer's invoices for a UBL upload", () => {
    expect(
      feedHref("demo", {
        kind: "invoice",
        engagement_uuid: eng,
        task_uuid: null,
      }),
    ).toBe(`/t/demo/engagements/${eng}/invoices`);
  });

  it("opens the document task of a document upload", () => {
    const href = feedHref("demo", {
      kind: "document",
      engagement_uuid: eng,
      task_uuid: task,
    });
    expect(href).toContain(`/t/demo/engagements/${eng}?`);
    expect(href).toContain(task);
  });

  it("falls back to the taxpayer's documents without a task", () => {
    expect(
      feedHref("demo", {
        kind: "document",
        engagement_uuid: eng,
        task_uuid: null,
      }),
    ).toBe(`/t/demo/engagements/${eng}/documents`);
  });

  it("links nowhere without an engagement", () => {
    expect(
      feedHref("demo", {
        kind: "receipt",
        engagement_uuid: "",
        task_uuid: null,
      }),
    ).toBeNull();
  });
});
