import { describe, expect, it } from "vitest";

import { groupFeed, type FeedUpload } from "./feed-groups";

function up(
  kind: FeedUpload["kind"],
  engagement: string,
  at: string,
  status = "done",
  task: string | null = null,
): FeedUpload {
  return {
    kind,
    uuid: `${kind}-${engagement}-${at}`,
    engagement_uuid: engagement,
    taxpayer_title: engagement.toUpperCase(),
    status,
    task_uuid: task,
    created_at: `2026-12-14T${at}:00Z`,
  };
}

describe("groupFeed", () => {
  it("art arda aynı mükellef ve tür tek satır; saat en yenininki", () => {
    const g = groupFeed([
      up("invoice", "a", "02:51"),
      up("invoice", "a", "02:50"),
      up("invoice", "a", "02:49"),
      up("receipt", "a", "02:40"),
      up("invoice", "a", "02:30"),
    ]);
    expect(g.map((x) => [x.latest.kind, x.count])).toEqual([
      ["invoice", 3],
      ["receipt", 1],
      ["invoice", 1],
    ]);
    expect(g[0].latest.created_at).toBe("2026-12-14T02:51:00Z");
  });

  it("başka mükellef, başarısız yükleme ve başka belge isteği ayrı kalır", () => {
    const g = groupFeed([
      up("receipt", "a", "03:00"),
      up("receipt", "b", "02:59"),
      up("receipt", "b", "02:58", "failed"),
      up("document", "b", "02:57", "submitted", "t1"),
      up("document", "b", "02:56", "submitted", "t2"),
      up("document", "b", "02:55", "submitted", "t2"),
    ]);
    expect(g.map((x) => [x.latest.engagement_uuid, x.count, x.failed])).toEqual(
      [
        ["a", 1, false],
        ["b", 1, false],
        ["b", 1, true],
        ["b", 1, false],
        ["b", 2, false],
      ],
    );
  });

  it("boş akış", () => {
    expect(groupFeed([])).toEqual([]);
  });
});
