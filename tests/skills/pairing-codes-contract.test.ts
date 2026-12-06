import { readFileSync } from "node:fs";

import { describe, expect, it } from "vitest";

// Roadmap phase 2 (docs/work/2026-11-30-radio-pairing-spec.md, D3/D4):
// a Matter device by its pairing code, a Z-Wave device by SmartStart.
const flat = (file: string) => readFileSync(file, "utf8").replace(/\s+/g, " ");

describe("Matter by code, Z-Wave by SmartStart (pairing-codes.md)", () => {
  const codes = flat("skills/integration-setup/pairing-codes.md");

  it("keeps the code a secret", () => {
    expect(codes).toContain("A code or QR text is a secret");
    expect(codes).toContain("Never repeat it");
  });

  it("sends one request alone in its plan, the QR as its text", () => {
    expect(codes).toContain("One request, alone in its plan");
    expect(codes).toContain('"qr_code_string":"<the QR text>"');
  });

  it("goes by the result and never applies an unconfirmed outcome again", () => {
    expect(codes).toContain("Go by what `ha-nova apply` returns, never by the yes alone");
    expect(codes).toContain("never apply the plan again");
  });

  it("leaves new Matter devices and classic inclusion to the Home Assistant UI", () => {
    expect(codes).toContain("a brand-new Matter device (the Home Assistant phone app");
    expect(codes).toContain("classic Z-Wave inclusion");
  });
});
