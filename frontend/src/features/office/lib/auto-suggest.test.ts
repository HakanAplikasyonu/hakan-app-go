import { describe, expect, it } from "vitest";

import {
  createAutoSuggester,
  isSuggesting,
  shouldAutoSuggest,
  type AutoSuggestInput,
} from "./auto-suggest";

const base: AutoSuggestInput = {
  canDecide: true,
  loaded: true,
  suggestionCount: 0,
  missingCodes: true,
  tried: false,
};

describe("shouldAutoSuggest (#1167)", () => {
  it("öneri yok, kodsuz satır var, yetki var: ister", () => {
    expect(shouldAutoSuggest(base)).toBe(true);
  });

  it("yüklenmeden, yetkisiz, öneri varken, kodlar tamken ya da denendiyse istemez", () => {
    expect(shouldAutoSuggest({ ...base, loaded: false })).toBe(false);
    expect(shouldAutoSuggest({ ...base, canDecide: false })).toBe(false);
    expect(shouldAutoSuggest({ ...base, suggestionCount: 2 })).toBe(false);
    expect(shouldAutoSuggest({ ...base, missingCodes: false })).toBe(false);
    expect(shouldAutoSuggest({ ...base, tried: true })).toBe(false);
  });
});

function deferred() {
  let resolve!: () => void;
  let reject!: (e: unknown) => void;
  const promise = new Promise<void>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

const flush = () => new Promise((r) => setTimeout(r, 0));

describe("createAutoSuggester", () => {
  it("aynı fatura için bir kez çalışır; zorla istenince yeniden", async () => {
    const s = createAutoSuggester();
    let calls = 0;
    const job = () => {
      calls++;
      return Promise.resolve();
    };
    expect(s.request("a", job)).toBe(true);
    expect(s.request("a", job)).toBe(false);
    await flush();
    expect(s.status("a")).toBe("done");
    expect(s.tried("a")).toBe(true);
    expect(s.request("a", job)).toBe(false);
    expect(calls).toBe(1);
    expect(s.request("a", job, true)).toBe(true);
    await flush();
    expect(calls).toBe(2);
  });

  it("sürmekte olan iş zorla da tekrarlanmaz", () => {
    const s = createAutoSuggester();
    const d = deferred();
    s.request("a", () => d.promise);
    expect(isSuggesting(s.status("a"))).toBe(true);
    expect(s.request("a", () => d.promise, true)).toBe(false);
  });

  it("aynı anda en çok üç iş; biten yerini sıradakine bırakır", async () => {
    const s = createAutoSuggester(3);
    const jobs = Array.from({ length: 5 }, () => deferred());
    let started = 0;
    jobs.forEach((d, i) =>
      s.request(`k${i}`, () => {
        started++;
        return d.promise;
      }),
    );
    expect(started).toBe(3);
    expect(s.status("k3")).toBe("queued");
    jobs[0]!.resolve();
    await flush();
    expect(started).toBe(4);
    expect(s.status("k0")).toBe("done");
    expect(s.status("k3")).toBe("running");
    jobs[1]!.reject(new Error("x"));
    await flush();
    expect(s.status("k1")).toBe("error");
    expect(started).toBe(5);
  });

  it("durum değişince dinleyicilere haber verir", async () => {
    const s = createAutoSuggester();
    let n = 0;
    const off = s.subscribe(() => n++);
    s.request("a", () => Promise.resolve());
    await flush();
    expect(n).toBeGreaterThanOrEqual(3); // queued, running, done
    off();
    const before = s.version();
    s.request("b", () => Promise.resolve());
    expect(s.version()).toBeGreaterThan(before);
  });
});
