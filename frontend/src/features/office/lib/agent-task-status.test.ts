import { describe, expect, it } from "vitest";

import { displayStatus } from "./agent-task-status";

describe("displayStatus", () => {
  it("belgesiz biten aktarım 'empty'", () => {
    expect(displayStatus({ status: "done", error_code: "NOTHING_TO_EXPORT" })).toBe("empty");
  });
  it("belgesi olup hiçbiri dosyaya girmeyen aktarım kontrol ister", () => {
    expect(
      displayStatus({ status: "done", error_code: "NOTHING_TO_EXPORT", display_status: "needs_check" }),
    ).toBe("needs_check");
    expect(
      displayStatus({ status: "done", error_code: "NOTHING_TO_EXPORT", display_status: "done" }),
    ).toBe("empty");
  });
  it("yardımcının almadığı görev 'not_taken'", () => {
    expect(displayStatus({ status: "failed", error_code: "HELPER_DID_NOT_TAKE" })).toBe("not_taken");
  });
  it("sunucunun sade durumu", () => {
    expect(displayStatus({ status: "queued", display_status: "waiting_helper" })).toBe("waiting_helper");
    expect(displayStatus({ status: "running", display_status: "uploading" })).toBe("uploading");
  });
  it("diğerleri olduğu gibi", () => {
    expect(displayStatus({ status: "done" })).toBe("done");
    expect(displayStatus({ status: "failed", error_code: "AGENT_TIMEOUT" })).toBe("failed");
    expect(displayStatus({ status: "queued", error_code: null })).toBe("queued");
  });
});
