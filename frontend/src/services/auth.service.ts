import axios from "axios"

// In development `/api` is proxied by Vite to the Go backend (see vite.config.ts).
const baseURL = import.meta.env.VITE_API_BASE_URL || "/api/v1"

export const authClient = axios.create({
  baseURL,
  timeout: 15000,
  withCredentials: false,
})

export interface AuthUser {
  id: string
  email: string
  email_verified: boolean
  name: string
  avatar_url?: string | null
  totp_enabled: boolean
  storage_used_bytes: number
  is_active: boolean
  created_at: string
  updated_at: string
}

export interface AuthTokens {
  access_token: string
  refresh_token: string
  expires_at: string
}

export interface LoginResult extends AuthTokens {
  user: AuthUser
}

function apiErrorMessage(error: unknown, fallback: string): string {
  if (axios.isAxiosError(error)) {
    const data = error.response?.data as { error?: string } | undefined
    if (data?.error) return data.error
    if (error.code === "ERR_NETWORK") {
      return "Cannot reach the server. Is the backend running on port 8080?"
    }
  }
  return fallback
}

/** True when the backend rejected a login because the email is unverified. */
export function isEmailNotVerifiedError(error: unknown): boolean {
  if (!axios.isAxiosError(error)) return false
  const data = error.response?.data as { code?: string } | undefined
  return data?.code === "email_not_verified"
}

export { apiErrorMessage }

export async function loginRequest(email: string, password: string): Promise<LoginResult> {
  const { data } = await authClient.post<LoginResult>("/auth/login", { email, password })
  return data
}

export interface RegisterResult {
  user: AuthUser
  emailSent: boolean
}

export async function registerRequest(
  name: string,
  email: string,
  password: string,
): Promise<RegisterResult> {
  const response = await authClient.post<AuthUser>("/auth/register", { name, email, password })
  return {
    user: response.data,
    emailSent: response.headers["x-verification-email-sent"] === "true",
  }
}

export async function refreshRequest(refreshToken: string): Promise<AuthTokens> {
  const { data } = await authClient.post<AuthTokens>("/auth/refresh", {
    refresh_token: refreshToken,
  })
  return data
}

export async function logoutRequest(refreshToken: string): Promise<void> {
  await authClient.post("/auth/logout", { refresh_token: refreshToken })
}

export async function verifyEmailRequest(token: string): Promise<void> {
  await authClient.post("/auth/verify-email", { token })
}

export async function resendVerificationRequest(email: string): Promise<void> {
  await authClient.post("/auth/resend-verification", { email })
}

export async function forgotPasswordRequest(email: string): Promise<void> {
  await authClient.post("/auth/forgot-password", { email })
}

export async function resetPasswordRequest(token: string, password: string): Promise<void> {
  await authClient.post("/auth/reset-password", { token, password })
}

export async function fetchMe(accessToken: string): Promise<AuthUser> {
  const { data } = await authClient.get<AuthUser>("/auth/me", {
    headers: { Authorization: `Bearer ${accessToken}` },
  })
  return data
}

/** Attaches a bearer token to all future auth-client requests. */
export function setAccessToken(token: string | null): void {
  if (token) {
    authClient.defaults.headers.common.Authorization = `Bearer ${token}`
  } else {
    delete authClient.defaults.headers.common.Authorization
  }
}

/** Builds the backend Google OAuth entry point URL. */
export function googleOAuthURL(): string {
  return `${baseURL}/auth/google`
}
