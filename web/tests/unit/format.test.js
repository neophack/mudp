import { describe, it, expect } from "vitest";
import { fmtMB, countryCodeFlag, csvCell, formatElapsed } from "@/utils/format";

describe("utils/format", () => {
  it("formats megabytes into MB or GB cleanly", () => {
    expect(fmtMB(0)).toBe("0 MB");
    expect(fmtMB(-10)).toBe("0 MB");
    expect(fmtMB(512.4)).toBe("512 MB");
    expect(fmtMB(2048)).toBe("2.0 GB");
  });

  it("maps ISO country codes to regional indicator flags", () => {
    expect(countryCodeFlag("US")).toBe("🇺🇸");
    expect(countryCodeFlag("cn")).toBe("🇨🇳");
    expect(countryCodeFlag("")).toBe("🌐");
    expect(countryCodeFlag("USA")).toBe("🌐");
  });

  it("escapes CSV cells with commas, quotes, or newlines", () => {
    expect(csvCell("plain")).toBe("plain");
    expect(csvCell("a,b")).toBe('"a,b"');
    expect(csvCell('a"b')).toBe('"a""b"');
    expect(csvCell("a\nb")).toBe('"a\nb"');
    expect(csvCell(null)).toBe("");
  });

  it("formats elapsed durations and clamps negative clock skew to 0s", () => {
    const now = 1_700_000_000_000;
    expect(formatElapsed(now + 5000, now)).toBe("0s");
    expect(formatElapsed(now - 45_000, now)).toBe("45s");
    expect(formatElapsed(now - 125_000, now)).toBe("2m 5s");
    expect(formatElapsed(now - 3_665_000, now)).toBe("1h 1m");
    expect(formatElapsed("invalid", now)).toBe("0s");
  });
});
