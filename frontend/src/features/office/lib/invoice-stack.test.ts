import { describe, expect, it } from "vitest";

import {
  cardBadge,
  createSaveQueue,
  findAll,
  pageCount,
  pageOf,
  pageRange,
  parseStackParam,
  runInBatches,
  searchCards,
  STACK_URL_MAX,
  stackKey,
  stepCard,
  stepMatch,
  type SaveTask,
} from "./invoice-stack";

/** Elle çözülen istekler: testi sunucunun ne zaman yanıt verdiği yönetir. */
function fakeServer() {
  const calls: {
    task: SaveTask;
    resolve: () => void;
    reject: (e: unknown) => void;
  }[] = [];
  const saved = new Map<string, string>();
  const run = (task: SaveTask) =>
    new Promise<void>((resolve, reject) => {
      calls.push({
        task,
        resolve: () => {
          saved.set(
            `${task.card}/${task.field}`,
            task.op.kind === "correct" ? task.op.code : "accept",
          );
          resolve();
        },
        reject,
      });
    });
  return { calls, saved, run };
}

const flush = () => new Promise((r) => setTimeout(r, 0));

describe("kayıt kuyruğu (#1167)", () => {
  it("kayıt sürerken gelen değişiklik kaybolmaz; son değer kaydedilir", async () => {
    const srv = fakeServer();
    const q = createSaveQueue({ run: srv.run });
    q.edit("A", "line-1", { kind: "correct", code: "600.01" });
    expect(srv.calls).toHaveLength(1);
    // İlk kayıt sürerken iki değişiklik daha: yalnızca sonuncusu gider.
    q.edit("A", "line-1", { kind: "correct", code: "600.02" });
    q.edit("A", "line-1", { kind: "correct", code: "600.03" });
    expect(q.card("A").status).toBe("saving");
    expect(q.opOf("A", "line-1")).toEqual({ kind: "correct", code: "600.03" });
    srv.calls[0]!.resolve();
    await flush();
    expect(srv.calls).toHaveLength(2);
    expect(srv.calls[1]!.task.op).toEqual({ kind: "correct", code: "600.03" });
    expect(q.card("A").status).toBe("saving");
    srv.calls[1]!.resolve();
    await flush();
    expect(srv.saved.get("A/line-1")).toBe("600.03");
    expect(q.card("A")).toMatchObject({ status: "idle", savedAny: true });
    expect(q.unsavedCards()).toEqual([]);
  });

  it("bir kartın kaydı öbür kartların bekleyen işini silmez", async () => {
    const srv = fakeServer();
    const q = createSaveQueue({ run: srv.run, concurrency: 10 });
    // Kaydırırken arka arkaya üç kart düzenlenir.
    q.edit("A", "f", { kind: "correct", code: "153.01" });
    q.edit("B", "f", { kind: "correct", code: "153.02" });
    q.edit("C", "f", { kind: "accept" });
    expect(q.unsavedCards().sort()).toEqual(["A", "B", "C"]);
    // B önce biter; A ve C hâlâ kaydediliyor görünür.
    srv.calls[1]!.resolve();
    await flush();
    expect(q.card("B").status).toBe("idle");
    expect(q.card("A").status).toBe("saving");
    expect(q.card("C").status).toBe("saving");
    srv.calls[0]!.resolve();
    srv.calls[2]!.resolve();
    await flush();
    expect([...srv.saved.keys()].sort()).toEqual(["A/f", "B/f", "C/f"]);
    expect(q.unsavedCards()).toEqual([]);
  });

  it("aynı anda çok düzenleme: eşzamanlılık sınırı aşılmaz, hepsi kaydedilir", async () => {
    let active = 0;
    let peak = 0;
    const done: string[] = [];
    const q = createSaveQueue({
      concurrency: 3,
      run: async (t) => {
        active++;
        peak = Math.max(peak, active);
        await flush();
        active--;
        done.push(`${t.card}/${t.field}`);
      },
    });
    for (let c = 0; c < 20; c++)
      for (let f = 0; f < 3; f++)
        q.edit(`card${c}`, `f${f}`, { kind: "correct", code: `600.0${f}` });
    for (let i = 0; i < 40 && q.unsavedCards().length; i++) await flush();
    expect(peak).toBeLessThanOrEqual(3);
    expect(done).toHaveLength(60);
    expect(q.unsavedCards()).toEqual([]);
  });

  it("geçici hata kendiliğinden yeniden denenir", async () => {
    let fail = 2;
    const sent: string[] = [];
    const timers: (() => void)[] = [];
    const q = createSaveQueue({
      retryDelays: [10, 10],
      schedule: (fn) => timers.push(fn),
      run: async (t) => {
        sent.push(t.card);
        if (fail-- > 0) throw new Error("network");
      },
    });
    q.edit("A", "f", { kind: "accept" });
    await flush();
    expect(q.card("A").status).toBe("saving");
    timers.shift()!();
    await flush();
    timers.shift()!();
    await flush();
    expect(sent).toEqual(["A", "A", "A"]);
    expect(q.card("A")).toMatchObject({ status: "idle", savedAny: true });
  });

  it("denemeler bitince kart Hata olur; tekrar dene ile kaydedilir", async () => {
    let up = false;
    const timers: (() => void)[] = [];
    const q = createSaveQueue({
      retryDelays: [1],
      schedule: (fn) => timers.push(fn),
      run: async () => {
        if (!up) throw new Error("down");
      },
    });
    q.edit("A", "f", { kind: "correct", code: "320.01" });
    q.edit("B", "f", { kind: "correct", code: "320.02" });
    await flush();
    timers.splice(0).forEach((fn) => fn());
    await flush();
    expect(q.card("A")).toMatchObject({ status: "error", failed: 1 });
    expect(q.unsavedCards().sort()).toEqual(["A", "B"]);
    // Değer kaybolmaz: ekran hatalı kartta da girilen kodu gösterir.
    expect(q.opOf("A", "f")).toEqual({ kind: "correct", code: "320.01" });
    up = true;
    q.retry("A");
    await flush();
    expect(q.card("A").status).toBe("idle");
    // B'ye dokunulmadı; o da kendi düğmesiyle denenir.
    expect(q.card("B").status).toBe("error");
    q.retry();
    await flush();
    expect(q.unsavedCards()).toEqual([]);
  });

  it("kalıcı hata (4xx) beklemeden Hata olur", async () => {
    const q = createSaveQueue({
      isPermanent: () => true,
      run: async () => {
        throw new Error("400");
      },
    });
    q.edit("A", "f", { kind: "correct", code: "1" });
    await flush();
    expect(q.card("A").status).toBe("error");
  });

  it("hatalı kayıt sürerken gelen yeni değer denenir", async () => {
    const srv = fakeServer();
    const q = createSaveQueue({ run: srv.run, isPermanent: () => true });
    q.edit("A", "f", { kind: "correct", code: "600.01" });
    q.edit("A", "f", { kind: "correct", code: "600.09" });
    srv.calls[0]!.reject(new Error("409"));
    await flush();
    expect(srv.calls).toHaveLength(2);
    srv.calls[1]!.resolve();
    await flush();
    expect(srv.saved.get("A/f")).toBe("600.09");
    expect(q.card("A").status).toBe("idle");
  });

  it("geçersiz kod kaydedilmez ve kapatırken sayılır", () => {
    const srv = fakeServer();
    const q = createSaveQueue({ run: srv.run });
    q.setInvalid("A", "f", true);
    expect(q.card("A").status).toBe("invalid");
    expect(q.unsavedCards()).toEqual(["A"]);
    expect(srv.calls).toHaveLength(0);
    q.edit("A", "f", { kind: "correct", code: "600.01" });
    expect(q.isInvalid("A", "f")).toBe(false);
  });

  it("onSaved her başarılı kayıttan sonra çağrılır; abone haber alır", async () => {
    const srv = fakeServer();
    const saved: string[] = [];
    let ticks = 0;
    const q = createSaveQueue({
      run: srv.run,
      onSaved: (t) => saved.push(t.card),
    });
    const off = q.subscribe(() => ticks++);
    q.edit("A", "f", { kind: "accept" });
    srv.calls[0]!.resolve();
    await flush();
    expect(saved).toEqual(["A"]);
    expect(ticks).toBeGreaterThan(0);
    off();
    const before = q.version();
    expect(before).toBeGreaterThan(0);
  });
});

describe("kart işareti", () => {
  const idle = {
    status: "idle" as const,
    inFlight: 0,
    failed: 0,
    invalid: 0,
    savedAny: false,
  };
  it("kuyruk önce, sonra sunucu durumu", () => {
    expect(
      cardBadge({
        loaded: true,
        queue: { ...idle, status: "error", failed: 1 },
        suggestionCount: 3,
        pendingLeft: 0,
      }),
    ).toBe("error");
    expect(
      cardBadge({
        loaded: true,
        queue: idle,
        suggestionCount: 3,
        pendingLeft: 1,
      }),
    ).toBe("needs_approval");
    expect(
      cardBadge({
        loaded: true,
        queue: idle,
        suggestionCount: 0,
        pendingLeft: 0,
      }),
    ).toBe("no_suggestions");
    expect(
      cardBadge({
        loaded: true,
        queue: idle,
        suggestionCount: 0,
        pendingLeft: 0,
        suggesting: true,
      }),
    ).toBe("suggesting");
    expect(
      cardBadge({
        loaded: true,
        queue: idle,
        suggestionCount: 3,
        pendingLeft: 0,
      }),
    ).toBe("saved");
    expect(
      cardBadge({
        loaded: false,
        queue: idle,
        suggestionCount: 0,
        pendingLeft: 0,
      }),
    ).toBe("loading");
  });
});

describe("arama", () => {
  it("Türkçe harflerle büyük / küçük harf ayrımsız bulur", () => {
    expect(findAll("İSTANBUL Şube", "istanbul")).toHaveLength(1);
    expect(findAll("Kalem kalem KALEM", "kalem")).toEqual([0, 6, 12]);
    expect(findAll("abc", " ")).toEqual([]);
  });
  it("kartlar ekrandaki sırayla taranır; Enter / Shift+Enter sarar", () => {
    const matches = searchCards(
      [
        {
          card: "A",
          fields: [
            { id: "no", text: "ABC-0001" },
            { id: "line-1", text: "Kırtasiye kalem" },
          ],
        },
        { card: "B", fields: [{ id: "note", text: "kalem ve kalem" }] },
      ],
      "kalem",
    );
    expect(matches).toEqual([
      { card: "A", field: "line-1", occurrence: 0 },
      { card: "B", field: "note", occurrence: 0 },
      { card: "B", field: "note", occurrence: 1 },
    ]);
    expect(stepMatch(-1, 3, false)).toBe(0);
    expect(stepMatch(2, 3, false)).toBe(0);
    expect(stepMatch(0, 3, true)).toBe(2);
    expect(stepMatch(0, 0, false)).toBe(-1);
  });
});

describe("klavye ve adres", () => {
  it("J / K ve oklar yazı kutusunda çalışmaz, Ctrl/Cmd+S her yerde", () => {
    expect(stackKey({ key: "j" })).toBe("next");
    expect(stackKey({ key: "ArrowUp" })).toBe("prev");
    expect(stackKey({ key: "j", inField: true })).toBeNull();
    expect(stackKey({ key: "s", metaKey: true, inField: true })).toBe("save");
    expect(stackKey({ key: "S", ctrlKey: true })).toBe("save");
    expect(stackKey({ key: "x" })).toBeNull();
  });
  it("adresteki seçim: geçersizler atılır, tekrar sayılmaz", () => {
    const a = "0b4a3c1e-1111-4222-8333-444455556666";
    const b = "0b4a3c1e-1111-4222-8333-444455557777";
    expect(parseStackParam(`${a},bad,${b.toUpperCase()},${a}`)).toEqual([a, b]);
    expect(parseStackParam(null)).toEqual([]);
  });
});

describe("sayfalar", () => {
  it("sayfa sayısı, kartın sayfası ve aralığı", () => {
    expect(pageCount(0)).toBe(1);
    expect(pageCount(120, 50)).toBe(3);
    expect(pageOf(49, 50)).toBe(0);
    expect(pageOf(50, 50)).toBe(1);
    expect(pageRange(2, 120, 50)).toEqual([100, 120]);
    expect(pageRange(5, 120, 50)).toEqual([120, 120]);
  });
  it("J / K sayfa sınırını geçer, uçlarda durur", () => {
    expect(stepCard(49, 120, false)).toBe(50);
    expect(stepCard(50, 120, true)).toBe(49);
    expect(stepCard(119, 120, false)).toBe(119);
    expect(stepCard(0, 120, true)).toBe(0);
  });
  it("adres en çok 100 fatura taşır", () => {
    const ids = Array.from(
      { length: 150 },
      (_, i) => `0b4a3c1e-1111-4222-8333-${String(i).padStart(12, "0")}`,
    );
    expect(parseStackParam(ids.join(","))).toHaveLength(STACK_URL_MAX);
  });
  it("gruplar sırayla çalışır, durdurulunca yeni grup başlamaz", async () => {
    const seen: number[] = [];
    const control = { stopped: false };
    const progress: number[] = [];
    const done = await runInBatches(
      [1, 2, 3, 4, 5],
      2,
      async (n) => {
        seen.push(n);
        if (n === 3) control.stopped = true;
      },
      control,
      (d) => progress.push(d),
    );
    expect(seen).toEqual([1, 2, 3, 4]);
    expect(done).toBe(4);
    expect(progress).toEqual([1, 2, 3, 4]);
  });
});
