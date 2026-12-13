import assert from "node:assert/strict";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, test, vi } from "vitest";

const dependencies = vi.hoisted(() => ({
  resetPassword: vi.fn(),
  resetPasswordWithCode: vi.fn(),
  routerReplace: vi.fn(),
}));

vi.mock("@/services/auth.service", () => ({
  authService: {
    resetPassword: dependencies.resetPassword,
    resetPasswordWithCode: dependencies.resetPasswordWithCode,
  },
}));
vi.mock("next/navigation", () => ({
  useRouter: () => ({ replace: dependencies.routerReplace }),
}));

import ResetPasswordPage from "@/modules/auth/reset-password-page";
import { TEXT } from "@/constants/text";

beforeEach(() => {
  dependencies.resetPassword.mockReset();
  dependencies.resetPasswordWithCode.mockReset();
  dependencies.routerReplace.mockReset();
  window.history.replaceState(
    {},
    "",
    "/reset-password#challenge_id=0192d3e4-1234-7abc-8def-0123456789ab",
  );
});

test("uses the email challenge and preserves leading zeros in the reset code", async () => {
  const user = userEvent.setup();
  dependencies.resetPasswordWithCode.mockResolvedValue({ success: true });
  render(<ResetPasswordPage />);

  await user.type(await screen.findByLabelText(TEXT.AUTH.RESET_CODE), "00123456");
  await user.type(screen.getByLabelText(TEXT.AUTH.NEW_PASSWORD), "new-password-123");
  await user.type(screen.getByLabelText(TEXT.AUTH.CONFIRM_PASSWORD), "new-password-123");
  await user.click(screen.getByRole("button", { name: TEXT.AUTH.RESET_PASSWORD }));

  await waitFor(() =>
    assert.deepEqual(dependencies.resetPasswordWithCode.mock.calls, [[
      "0192d3e4-1234-7abc-8def-0123456789ab",
      "00123456",
      "new-password-123",
    ]]),
  );
  assert.equal(dependencies.resetPassword.mock.calls.length, 0);
  assert.equal(window.location.hash, "");
});
