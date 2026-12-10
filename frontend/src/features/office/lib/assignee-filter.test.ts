import { describe, expect, it } from "vitest";

import {
  assigneeNames,
  assigneeOptions,
  matchesAssignee,
  parseAssigneeFilter,
} from "./assignee-filter";

const A = {
  user_uuid: "0b6c1a52-1d7e-4b1a-9f3e-0a1b2c3d4e5f",
  name: "Zeynep Deneme",
};
const B = {
  user_uuid: "7d0e2f63-2c8f-4c2b-8a4f-1b2c3d4e5f60",
  name: "Ali Örnek",
};

describe("parseAssigneeFilter", () => {
  it("hepsi, ben, atanmamış ya da üye uuid'si", () => {
    expect(parseAssigneeFilter(null)).toBe("all");
    expect(parseAssigneeFilter("")).toBe("all");
    expect(parseAssigneeFilter("me")).toBe("me");
    expect(parseAssigneeFilter("none")).toBe("none");
    expect(parseAssigneeFilter(A.user_uuid.toUpperCase())).toBe(A.user_uuid);
    expect(parseAssigneeFilter("baskasi")).toBe("all");
  });
});

describe("matchesAssignee", () => {
  it("süzgece göre satır", () => {
    expect(matchesAssignee([A], "all", null)).toBe(true);
    expect(matchesAssignee([], "none", null)).toBe(true);
    expect(matchesAssignee([A], "none", null)).toBe(false);
    expect(matchesAssignee([A, B], "me", B.user_uuid)).toBe(true);
    expect(matchesAssignee([A], "me", B.user_uuid)).toBe(false);
    expect(matchesAssignee([A], "me", null)).toBe(false);
    expect(matchesAssignee([A], A.user_uuid, null)).toBe(true);
    expect(matchesAssignee(undefined, B.user_uuid, null)).toBe(false);
  });
});

describe("assigneeOptions", () => {
  it("satırlardaki üyeler, bir kez, ada göre", () => {
    expect(
      assigneeOptions([{ assignees: [A, B] }, { assignees: [A] }, {}]),
    ).toEqual([B, A]);
    expect(assigneeNames([A, B])).toBe("Zeynep Deneme, Ali Örnek");
    expect(assigneeNames(null)).toBe("");
  });
});
