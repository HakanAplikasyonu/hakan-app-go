import { describe, expect, it } from "vitest";

import { RealtimeEvents } from "@/lib/realtime/events";

import { agentTaskKeys } from "../services/agent-tasks.service";
import { agentKeys } from "../services/agents.service";
import { journalKeys } from "../services/journals.service";
import { sgkKeys } from "../services/sgk.service";
import { affectedByDesktopEvent, isDesktopEvent } from "./desktop-live";

const slug = "Demo-Ofis";
const hit = (type: string, key: readonly unknown[]) =>
  affectedByDesktopEvent(type, slug, key);

describe("masaüstünün canlı olayları", () => {
  it("görev değişince aktarım satırları ve SGK görevleri yeniden okunur", () => {
    const type = RealtimeEvents.DesktopTasksChanged;
    expect(hit(type, agentTaskKeys.all(slug))).toBe(true);
    expect(hit(type, agentTaskKeys.edefter(slug, "e1"))).toBe(true);
    expect(hit(type, sgkKeys.tasks(slug, "e1"))).toBe(true);
    expect(hit(type, agentKeys.list(slug))).toBe(false);
  });

  it("klasöre aktarım, ayar ve bilgisayar olayları kendi listelerini yeniler", () => {
    const transfers = RealtimeEvents.DesktopTransfersChanged;
    expect(hit(transfers, journalKeys.officeTransfers(slug))).toBe(true);
    expect(hit(transfers, journalKeys.transfers(slug, "e1"))).toBe(true);
    expect(hit(transfers, agentTaskKeys.all(slug))).toBe(false);
    expect(
      hit(RealtimeEvents.DesktopSettingsChanged, agentTaskKeys.settings(slug)),
    ).toBe(true);
    expect(
      hit(RealtimeEvents.DesktopAgentsChanged, agentKeys.list(slug)),
    ).toBe(true);
  });

  it("başka ofisin sorgularına ve başka olaylara dokunmaz", () => {
    const type = RealtimeEvents.DesktopTasksChanged;
    expect(hit(type, agentTaskKeys.all("baska-ofis"))).toBe(false);
    expect(hit("notification.created", agentTaskKeys.all(slug))).toBe(false);
    expect(isDesktopEvent(type)).toBe(true);
    expect(isDesktopEvent("notification.created")).toBe(false);
  });
});
