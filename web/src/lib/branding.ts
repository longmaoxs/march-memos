export const DEFAULT_FAVICON = "/favicon.svg?v=bird-blue";
export const PRODUCT_NAME = "march-memos";

const LEGACY_PRODUCT_NAMES = new Set(["Memos", "Louis-memos", "louis-memos"]);

// An instance may still hold the old default title after an upgrade. Treat it
// as unbranded so the renamed product identity takes effect without resetting
// every saved instance setting.
export const getInstanceTitle = (title?: string): string => {
  const normalized = title?.trim();
  return !normalized || LEGACY_PRODUCT_NAMES.has(normalized) ? PRODUCT_NAME : normalized;
};

// Earlier versions persisted /logo.webp when restoring the default profile.
// Treat built-in URLs as defaults so those instances also get the themeable SVG.
export const getCustomLogoUrl = (logoUrl?: string): string | undefined =>
  !logoUrl || logoUrl === "/logo.webp" || logoUrl === "/logo.svg" ? undefined : logoUrl;
