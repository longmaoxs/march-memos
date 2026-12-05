import { describe, expect, it } from "vitest";
import { getInstanceTitle, PRODUCT_NAME } from "@/lib/branding";

describe("getInstanceTitle", () => {
  it.each([undefined, "", "Memos", "Louis-memos", "louis-memos"])(
    "maps the legacy default title %s to the current product name",
    (title) => {
      expect(getInstanceTitle(title)).toBe(PRODUCT_NAME);
    },
  );

  it("keeps a custom instance title", () => {
    expect(getInstanceTitle("Team Notes")).toBe("Team Notes");
  });
});
