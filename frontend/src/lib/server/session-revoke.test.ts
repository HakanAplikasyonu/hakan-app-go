import { beforeEach, describe, expect, it, vi } from "vitest";

const fetchUpstream = vi.fn();
vi.mock("@/lib/server/upstream", () => ({
  fetchUpstream: (...args: unknown[]) => fetchUpstream(...args),
}));

const { revokeApiSession } = await import("./session-revoke");

function reply(status: number, body: unknown = {}) {
  return {
    status,
    headers: new Headers(),
    body: new TextEncoder().encode(JSON.stringify(body)).buffer,
  };
}

function bodyOf(call: unknown[]) {
  const init = call[1] as { body: string; headers: Record<string, string> };
  return {
    json: JSON.parse(init.body) as Record<string, string>,
    auth: init.headers.Authorization,
  };
}

describe("revokeApiSession", () => {
  beforeEach(() => fetchUpstream.mockReset());

  it("signs out with the stored pair while the access token is valid", async () => {
    fetchUpstream.mockResolvedValueOnce(reply(200));
    await revokeApiSession("access-1", "refresh-valid");
    expect(fetchUpstream).toHaveBeenCalledTimes(1);
    expect(fetchUpstream.mock.calls[0]![0]).toBe("auth/logout");
    const { json, auth } = bodyOf(fetchUpstream.mock.calls[0]!);
    expect(json.refresh_token).toBe("refresh-valid");
    expect(auth).toBe("Bearer access-1");
  });

  it("rotates once and signs out when the access token has expired", async () => {
    fetchUpstream
      .mockResolvedValueOnce(reply(401))
      .mockResolvedValueOnce(
        reply(200, {
          data: { access_token: "access-2", refresh_token: "refresh-2" },
        }),
      )
      .mockResolvedValueOnce(reply(200));
    await revokeApiSession("access-old", "refresh-expired-access");
    expect(fetchUpstream.mock.calls.map((c) => c[0])).toEqual([
      "auth/logout",
      "auth/refresh",
      "auth/logout",
    ]);
    const last = bodyOf(fetchUpstream.mock.calls[2]!);
    expect(last.json.refresh_token).toBe("refresh-2");
    expect(last.auth).toBe("Bearer access-2");
  });

  it("stops when the refresh token is already gone", async () => {
    fetchUpstream.mockResolvedValueOnce(reply(401));
    await revokeApiSession(null, "refresh-gone");
    expect(fetchUpstream).toHaveBeenCalledTimes(1);
    expect(fetchUpstream.mock.calls[0]![0]).toBe("auth/refresh");
  });

  it("revokes a refresh token only once", async () => {
    fetchUpstream.mockResolvedValue(reply(200));
    await revokeApiSession("a", "refresh-once");
    await revokeApiSession("a", "refresh-once");
    expect(fetchUpstream).toHaveBeenCalledTimes(1);
  });

  it("does nothing without a refresh token", async () => {
    await revokeApiSession("a", null);
    expect(fetchUpstream).not.toHaveBeenCalled();
  });
});
