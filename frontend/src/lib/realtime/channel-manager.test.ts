import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const subscriptionToken = vi.fn(async () => ({ token: "t" }));
const removeSubscription = vi.fn();
const unsubscribed: string[] = [];

function fakeSubscription(channel: string) {
  return {
    state: "unsubscribed",
    on: vi.fn(),
    subscribe: vi.fn(),
    ready: vi.fn(async () => undefined),
    unsubscribe: vi.fn(() => unsubscribed.push(channel)),
  };
}

const client = {
  getSubscription: vi.fn(() => null),
  newSubscription: vi.fn((channel: string) => fakeSubscription(channel)),
  removeSubscription,
};

vi.mock("centrifuge", () => ({
  SubscriptionState: { Subscribed: "subscribed", Subscribing: "subscribing" },
}));
vi.mock("@/lib/realtime/connection-manager", () => ({
  connectionManager: {
    connect: vi.fn(async () => undefined),
    getClient: () => client,
  },
}));
vi.mock("@/lib/realtime/debug", () => ({
  realtimeDebug: { patch: vi.fn(), recordEvent: vi.fn() },
}));
vi.mock("@/lib/realtime/event-dispatcher", () => ({
  realtimeEventDispatcher: { emit: vi.fn() },
}));
vi.mock("@/services/realtime.service", () => ({
  realtimeService: { subscriptionToken },
}));

const { ChannelManager, CHANNEL_RELEASE_DELAY_MS } =
  await import("./channel-manager");

describe("ChannelManager kanal bırakma (#1071)", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    subscriptionToken.mockClear();
    unsubscribed.length = 0;
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it("son dinleyici gidip hemen geri gelirse yeni jeton istenmez", async () => {
    const m = new ChannelManager();
    const off = await m.subscribe("org:a", () => undefined);
    off();
    await m.subscribe("org:a", () => undefined);
    await vi.advanceTimersByTimeAsync(CHANNEL_RELEASE_DELAY_MS * 2);

    expect(subscriptionToken).toHaveBeenCalledTimes(1);
    expect(unsubscribed).toEqual([]);
    expect(m.getActiveChannels()).toEqual(["org:a"]);
  });

  it("dinleyicisiz kalan kanal süre dolunca bırakılır", async () => {
    const m = new ChannelManager();
    const off = await m.subscribe("org:a", () => undefined);
    off();
    expect(m.getActiveChannels()).toEqual(["org:a"]);

    await vi.advanceTimersByTimeAsync(CHANNEL_RELEASE_DELAY_MS);

    expect(unsubscribed).toEqual(["org:a"]);
    expect(m.getActiveChannels()).toEqual([]);
  });
});
