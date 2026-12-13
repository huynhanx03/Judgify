import assert from "node:assert/strict";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, test, vi } from "vitest";

const dependencies = vi.hoisted(() => ({
  getTOTPStatus: vi.fn(),
  setupTOTP: vi.fn(),
  confirmTOTP: vi.fn(),
  disableTOTP: vi.fn(),
}));

vi.mock("@/services/auth.service", () => ({
  authService: {
    getTOTPStatus: dependencies.getTOTPStatus,
    setupTOTP: dependencies.setupTOTP,
    confirmTOTP: dependencies.confirmTOTP,
    disableTOTP: dependencies.disableTOTP,
  },
}));
vi.mock("@/contexts/locale-context", () => ({
  useLocale: () => ({ t: (key: string) => key }),
}));

import { TOTPSecurityCard } from "@/modules/profile/totp-security-card";

const disabledStatus = { enabled: false, recovery_codes_remaining: 0 };
const enabledStatus = { enabled: true, recovery_codes_remaining: 10 };
const codes = Array.from({ length: 10 }, (_, index) =>
  `${String(index).padStart(8, "A")}-12345678-12345678-12345678`,
);

beforeEach(() => {
  dependencies.getTOTPStatus.mockReset();
  dependencies.setupTOTP.mockReset();
  dependencies.confirmTOTP.mockReset();
  dependencies.disableTOTP.mockReset();
});

test("enrolls TOTP, reveals one-time recovery codes, then disables with a fresh proof", async () => {
  const user = userEvent.setup();
  dependencies.getTOTPStatus
    .mockResolvedValueOnce(disabledStatus)
    .mockResolvedValueOnce(enabledStatus)
    .mockResolvedValueOnce(disabledStatus);
  dependencies.setupTOTP.mockResolvedValue({
    setup_id: "0192d3e4-1234-7abc-8def-0123456789ab",
    qr_data_url: "data:image/png;base64,AA==",
    setup_key: "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP",
    expires_at: "2030-01-01T00:00:00Z",
  });
  dependencies.confirmTOTP.mockResolvedValue({ enabled: true, recovery_codes: codes });
  dependencies.disableTOTP.mockResolvedValue({ success: true });

  render(<TOTPSecurityCard />);
  await user.click(await screen.findByRole("button", { name: "PROFILE.TOTP.ENABLE" }));

  const qr = await screen.findByRole("img", { name: "PROFILE.TOTP.SETUP_TITLE" });
  assert.equal(qr.getAttribute("src"), "data:image/png;base64,AA==");
  await user.type(screen.getByLabelText("PROFILE.TOTP.CODE"), "000012");
  await user.click(screen.getByRole("button", { name: "PROFILE.TOTP.CONFIRM" }));

  await waitFor(() => assert.deepEqual(dependencies.confirmTOTP.mock.calls, [[
    "0192d3e4-1234-7abc-8def-0123456789ab",
    "000012",
  ]]));
  assert.equal(screen.getAllByRole("listitem").length, 10);
  assert.ok(screen.getByText("PROFILE.TOTP.RECOVERY_CODES_DESCRIPTION"));

  await user.click(screen.getByRole("button", { name: "PROFILE.TOTP.SAVED_CODES" }));
  await user.click(await screen.findByRole("button", { name: "PROFILE.TOTP.DISABLE" }));
  await user.type(screen.getByLabelText("PROFILE.TOTP.CODE"), "000034");
  await user.click(screen.getByRole("button", { name: "PROFILE.TOTP.DISABLE" }));

  await waitFor(() => assert.deepEqual(dependencies.disableTOTP.mock.calls, [["totp", "000034"]]));
  await screen.findByRole("button", { name: "PROFILE.TOTP.ENABLE" });
});
