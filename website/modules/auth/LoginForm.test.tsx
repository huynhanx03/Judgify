import assert from "node:assert/strict";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, test, vi } from "vitest";

const dependencies = vi.hoisted(() => ({
  login: vi.fn(),
  completeMFA: vi.fn(),
  notifyError: vi.fn(),
  notifySuccess: vi.fn(),
  startOAuth: vi.fn(),
}));

vi.mock("@/contexts/auth-context", () => ({
  useAuth: () => ({ login: dependencies.login, completeMFA: dependencies.completeMFA }),
}));
vi.mock("@/contexts/locale-context", () => ({
  useLocale: () => ({ t: (key: string) => key }),
}));
vi.mock("@/services/auth.service", () => ({
  authService: { startOAuth: dependencies.startOAuth },
}));
vi.mock("@/lib/toast", () => ({
  notify: { error: dependencies.notifyError, success: dependencies.notifySuccess },
}));

import LoginForm from "@/modules/auth/LoginForm";
import { TEXT } from "@/constants/text";
import { OAUTH_PROVIDERS } from "@/constants/identity";
import { APP_ROUTES } from "@/constants/routes";

function renderLoginForm() {
  return render(<LoginForm />);
}

beforeEach(() => {
  dependencies.login.mockReset();
  dependencies.completeMFA.mockReset();
  dependencies.notifyError.mockReset();
  dependencies.notifySuccess.mockReset();
  dependencies.startOAuth.mockReset();
});

test("submits credentials through the canonical auth context and announces success", async () => {
  const user = userEvent.setup();
  dependencies.login.mockResolvedValue({ status: "authenticated", session: {} });
  renderLoginForm();

  await user.type(screen.getByLabelText(TEXT.AUTH.USERNAME), "judgify-user");
  await user.type(screen.getByLabelText(TEXT.AUTH.PASSWORD), "correct horse battery staple");
  await user.click(screen.getByRole("button", { name: TEXT.AUTH.LOGIN_BUTTON }));

  await waitFor(() => assert.deepEqual(dependencies.login.mock.calls, [[{
    username: "judgify-user",
    password: "correct horse battery staple",
  }]]));
  assert.deepEqual(dependencies.notifySuccess.mock.calls, [[TEXT.AUTH.LOGIN_SUCCESS]]);
});

test("maps a credential failure to safe localized feedback without exposing the cause", async () => {
  const user = userEvent.setup();
  dependencies.login.mockRejectedValue(new Error("backend implementation detail"));
  renderLoginForm();

  await user.type(screen.getByLabelText(TEXT.AUTH.USERNAME), "judgify-user");
  await user.type(screen.getByLabelText(TEXT.AUTH.PASSWORD), "wrong-password");
  await user.click(screen.getByRole("button", { name: TEXT.AUTH.LOGIN_BUTTON }));

  await waitFor(() => assert.deepEqual(dependencies.notifyError.mock.calls, [[TEXT.AUTH.LOGIN_ERROR]]));
  assert.doesNotMatch(JSON.stringify(dependencies.notifyError.mock.calls), /implementation detail/);
});

test("OAuth-start failures recover the controls and use provider-specific safe feedback", async () => {
  const user = userEvent.setup();
  const provider = OAUTH_PROVIDERS[0];
  const name = TEXT.AUTH.OAUTH_PROVIDER_NAME[provider];
  dependencies.startOAuth.mockRejectedValue(new TypeError("network unavailable"));
  renderLoginForm();

  await user.click(screen.getByRole("button", { name: TEXT.AUTH.OAUTH_LOGIN_WITH(name) }));
  await waitFor(() => assert.deepEqual(dependencies.startOAuth.mock.calls, [[provider]]));
  await waitFor(() => assert.deepEqual(dependencies.notifyError.mock.calls, [[
    TEXT.AUTH.OAUTH_START_ERROR(name),
  ]]));
  assert.equal(screen.getByRole("button", { name: TEXT.AUTH.OAUTH_LOGIN_WITH(name) }).hasAttribute("disabled"), false);
});

test("holds a successful first factor at the shared MFA challenge without announcing a session", async () => {
  const user = userEvent.setup();
  const challenge = {
    status: "mfa_required" as const,
    challenge_id: "0192d3e4-1234-7abc-8def-0123456789ab",
    expires_at: "2030-01-01T00:00:00Z",
  };
  dependencies.login.mockResolvedValue({ status: "mfa_required", challenge });
  dependencies.completeMFA.mockResolvedValue(undefined);
  renderLoginForm();

  await user.type(screen.getByLabelText(TEXT.AUTH.USERNAME), "judgify-user");
  await user.type(screen.getByLabelText(TEXT.AUTH.PASSWORD), "correct horse battery staple");
  await user.click(screen.getByRole("button", { name: TEXT.AUTH.LOGIN_BUTTON }));

  const code = await screen.findByLabelText("AUTH.MFA_CODE");
  assert.equal((code as HTMLInputElement).disabled, false);
  await user.type(code, "001234");
  await user.click(screen.getByRole("button", { name: "AUTH.MFA_VERIFY" }));

  await waitFor(() => assert.deepEqual(dependencies.completeMFA.mock.calls, [[
    challenge,
    "totp",
    "001234",
    APP_ROUTES.ARENA,
  ]]));
  assert.equal(dependencies.notifySuccess.mock.calls.length, 0);
});

test("clears the password before returning from an MFA challenge", async () => {
  const user = userEvent.setup();
  dependencies.login.mockResolvedValue({
    status: "mfa_required",
    challenge: {
      status: "mfa_required",
      challenge_id: "0192d3e4-1234-7abc-8def-0123456789ab",
      expires_at: "2030-01-01T00:00:00Z",
    },
  });
  renderLoginForm();

  await user.type(screen.getByLabelText(TEXT.AUTH.USERNAME), "judgify-user");
  await user.type(screen.getByLabelText(TEXT.AUTH.PASSWORD), "correct horse battery staple");
  await user.click(screen.getByRole("button", { name: TEXT.AUTH.LOGIN_BUTTON }));
  const code = await screen.findByLabelText("AUTH.MFA_CODE");
  assert.equal((code as HTMLInputElement).disabled, false);
  await user.click(screen.getByRole("button", { name: "AUTH.MFA_BACK_TO_LOGIN" }));

  assert.equal((screen.getByLabelText(TEXT.AUTH.PASSWORD) as HTMLInputElement).value, "");
});

test("submits a recovery code as a string through the shared MFA challenge", async () => {
  const user = userEvent.setup();
  const challenge = {
    status: "mfa_required" as const,
    challenge_id: "0192d3e4-1234-7abc-8def-0123456789ab",
    expires_at: "2030-01-01T00:00:00Z",
  };
  const recoveryCode = "00000001-12345678-12345678-12345678";
  dependencies.login.mockResolvedValue({ status: "mfa_required", challenge });
  dependencies.completeMFA.mockResolvedValue(undefined);
  renderLoginForm();

  await user.type(screen.getByLabelText(TEXT.AUTH.USERNAME), "judgify-user");
  await user.type(screen.getByLabelText(TEXT.AUTH.PASSWORD), "correct horse battery staple");
  await user.click(screen.getByRole("button", { name: TEXT.AUTH.LOGIN_BUTTON }));
  await screen.findByLabelText("AUTH.MFA_CODE");
  await user.click(screen.getByRole("button", { name: "AUTH.MFA_RECOVERY_METHOD" }));
  await user.type(screen.getByLabelText("AUTH.MFA_CODE"), recoveryCode);
  await user.click(screen.getByRole("button", { name: "AUTH.MFA_VERIFY" }));

  await waitFor(() => assert.deepEqual(dependencies.completeMFA.mock.calls, [[
    challenge,
    "recovery_code",
    recoveryCode,
    APP_ROUTES.ARENA,
  ]]));
});
