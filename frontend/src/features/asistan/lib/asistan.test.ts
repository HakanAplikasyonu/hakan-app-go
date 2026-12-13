import { describe, expect, it } from "vitest";

import {
  checkFile,
  engagementFromPath,
  linkHref,
  monthLabel,
  newBatchId,
  parseSSE,
  runQueue,
  shortTitle,
} from "./asistan";

const ENG = "0b1c2d3e-4f50-4a6b-8c7d-9e0f1a2b3c4d";

describe("checkFile", () => {
  it("takes photos, PDFs, XML, ZIP, sheets and statements", () => {
    for (const name of [
      "fis.JPG",
      "IMG_0001.heic",
      "ekstre.pdf",
      "fatura.xml",
      "toplu.zip",
      "mizan.xlsx",
      "hareket.csv",
      "ekstre.sta",
      "ekstre.txt",
    ])
      expect(checkFile(name, 10)).toBe("ok");
  });
  it("refuses other types, empty and too large files", () => {
    expect(checkFile("setup.exe", 10)).toBe("type");
    expect(checkFile("fis.jpg", 0)).toBe("empty");
    expect(checkFile("fis.jpg", 21 * 1024 * 1024)).toBe("size");
  });
});

describe("runQueue", () => {
  it("never runs more than the limit at once and finishes every item", async () => {
    let running = 0;
    let peak = 0;
    const done: number[] = [];
    await runQueue([1, 2, 3, 4, 5, 6, 7], 3, async (n) => {
      running++;
      peak = Math.max(peak, running);
      try {
        await new Promise((r) => setTimeout(r, n % 3));
        if (n === 4) throw new Error("one file failed");
        done.push(n);
      } finally {
        running--;
      }
    });
    expect(peak).toBeLessThanOrEqual(3);
    expect(done.sort()).toEqual([1, 2, 3, 5, 6, 7]);
  });
  it("handles an empty list", async () => {
    await expect(
      runQueue([], 3, async () => undefined),
    ).resolves.toBeUndefined();
  });
});

describe("parseSSE", () => {
  it("splits complete events and keeps the tail", () => {
    const { events, rest } = parseSSE(
      'event: status\ndata: {"text":"Okunuyor"}\n\nevent: delta\ndata: {"text":"Atlas"}\n\nevent: del',
    );
    expect(events).toEqual([
      { event: "status", data: '{"text":"Okunuyor"}' },
      { event: "delta", data: '{"text":"Atlas"}' },
    ]);
    expect(rest).toBe("event: del");
  });
  it("reads CRLF streams", () => {
    expect(parseSSE("event: done\r\ndata: {}\r\n\r\n").events).toEqual([
      { event: "done", data: "{}" },
    ]);
  });
});

describe("linkHref", () => {
  it("opens the month screen with the period", () => {
    expect(
      linkHref("demo-smmm", {
        screen: "month",
        engagement_uuid: ENG,
        period: "2026-10",
      }),
    ).toBe(`/t/demo-smmm/engagements/${ENG}/month?period=2026-10`);
  });
  it("opens a list screen of the engagement", () => {
    expect(
      linkHref("demo-smmm", {
        screen: "expenses",
        engagement_uuid: ENG,
        period: "2026-10",
      }),
    ).toBe(`/t/demo-smmm/engagements/${ENG}/expenses?period=2026-10`);
  });
  it("sends a waiting file to the agent documents list", () => {
    expect(linkHref("demo-smmm", { screen: "agent_documents" })).toBe(
      "/t/demo-smmm/agents",
    );
  });
});

describe("context and labels", () => {
  it("reads the engagement of the open page", () => {
    expect(engagementFromPath(`/t/demo-smmm/engagements/${ENG}/month`)).toBe(
      ENG,
    );
    expect(engagementFromPath("/t/demo-smmm/copilot")).toBeUndefined();
  });
  it("writes months and titles the Turkish way", () => {
    expect(monthLabel("2026-10")).toBe("Ekim 2026");
    expect(shortTitle("Atlas Gıda Ticaret A.Ş.")).toBe("Atlas Gıda");
  });
  it("makes short unique batch ids", () => {
    const a = newBatchId(1);
    expect(a.length).toBeLessThanOrEqual(64);
    expect(a).not.toBe(newBatchId(1));
  });
});
