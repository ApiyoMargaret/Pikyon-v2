import React, { createContext, useCallback, useContext, useEffect, useRef, useState } from "react"
import {
  type AuthTokens,
  type AuthUser,
  type RegisterResult,
  apiErrorMessage,
  fetchMe,
  forgotPasswordRequest,
  isEmailNotVerifiedError,
  loginRequest,
  logoutRequest,
  refreshRequest,
  registerRequest,
  resendVerificationRequest,
  resetPasswordRequest,
  setAccessToken,
  verifyEmailRequest,
} from "@/services/auth.service"

const USER_STORAGE_KEY = "pikyon_user"
const REFRESH_STORAGE_KEY = "pikyon_refresh_token"

export type { AuthUser }

export interface AuthContextValue {
  user: AuthUser | null
  isLoading: boolean
  error: string | null
  /** Email awaiting verification after a blocked login, if any. */
  pendingVerificationEmail: string | null
  login: (email: string, password: string) => Promise<AuthUser>
  register: (name: string, email: string, password: string) => Promise<RegisterResult>
  logout: () => Promise<void>
  resendVerification: (email: string) => Promise<void>
  verifyEmail: (token: string) => Promise<void>
  forgotPassword: (email: string) => Promise<void>
  resetPassword: (token: string, password: string) => Promise<void>
  completeOAuth: (tokens: AuthTokens) => Promise<AuthUser>
  clearError: () => void
}

const notReady = async (): Promise<AuthUser> => {
  throw new Error("AuthProvider is not mounted")
}

export const AuthContext = createContext<AuthContextValue>({
  user: null,
  isLoading: false,
  error: null,
  pendingVerificationEmail: null,
  login: notReady,
  register: async () => {
    throw new Error("AuthProvider is not mounted")
  },
  logout: async () => {},
  resendVerification: async () => {},
  verifyEmail: async () => {},
  forgotPassword: async () => {},
  resetPassword: async () => {},
  completeOAuth: notReady,
  clearError: () => {},
})

export const useAuth = () => useContext(AuthContext)

function readStoredUser(): AuthUser | null {
  if (typeof window === "undefined") return null
  const raw = localStorage.getItem(USER_STORAGE_KEY)
  if (!raw) return null
  try {
    return JSON.parse(raw) as AuthUser
  } catch {
    localStorage.removeItem(USER_STORAGE_KEY)
    return null
  }
}

export const AuthProvider = ({ children }: { children: React.ReactNode }) => {
  const [user, setUser] = useState<AuthUser | null>(readStoredUser)
  // Access tokens stay in memory only (ADR-016); the refresh token is persisted.
  const accessTokenRef = useRef<string | null>(null)
  const [isLoading, setIsLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [pendingVerificationEmail, setPendingVerificationEmail] = useState<string | null>(null)

  const applyTokens = useCallback((tokens: AuthTokens) => {
    accessTokenRef.current = tokens.access_token
    setAccessToken(tokens.access_token)
    localStorage.setItem(REFRESH_STORAGE_KEY, tokens.refresh_token)
  }, [])

  const clearSession = useCallback(() => {
    accessTokenRef.current = null
    setAccessToken(null)
    setUser(null)
    localStorage.removeItem(USER_STORAGE_KEY)
    localStorage.removeItem(REFRESH_STORAGE_KEY)
  }, [])

  // Restore the session on first load by rotating the stored refresh token.
  useEffect(() => {
    let cancelled = false

    const restore = async () => {
      const storedRefresh = localStorage.getItem(REFRESH_STORAGE_KEY)
      if (!storedRefresh) {
        setIsLoading(false)
        return
      }

      try {
        const tokens = await refreshRequest(storedRefresh)
        if (cancelled) return
        applyTokens(tokens)
      } catch {
        if (!cancelled) clearSession()
      } finally {
        if (!cancelled) setIsLoading(false)
      }
    }

    void restore()
    return () => {
      cancelled = true
    }
  }, [applyTokens, clearSession])

  const login = useCallback(
    async (email: string, password: string): Promise<AuthUser> => {
      setIsLoading(true)
      setError(null)
      setPendingVerificationEmail(null)
      try {
        const result = await loginRequest(email, password)
        applyTokens(result)
        setUser(result.user)
        localStorage.setItem(USER_STORAGE_KEY, JSON.stringify(result.user))
        return result.user
      } catch (err) {
        if (isEmailNotVerifiedError(err)) {
          setPendingVerificationEmail(email)
        } else {
          setPendingVerificationEmail(null)
        }
        const message = apiErrorMessage(err, "Login failed. Check your email and password.")
        setError(message)
        throw new Error(message)
      } finally {
        setIsLoading(false)
      }
    },
    [applyTokens],
  )

  const register = useCallback(
    async (name: string, email: string, password: string): Promise<RegisterResult> => {
      setIsLoading(true)
      setError(null)
      try {
        return await registerRequest(name, email, password)
      } catch (err) {
        const message = apiErrorMessage(err, "Registration failed. Please try again.")
        setError(message)
        throw new Error(message)
      } finally {
        setIsLoading(false)
      }
    },
    [],
  )

  const logout = useCallback(async (): Promise<void> => {
    const refreshToken = localStorage.getItem(REFRESH_STORAGE_KEY)
    if (refreshToken) {
      try {
        await logoutRequest(refreshToken)
      } catch {
        // Clearing local state is more important than server-side revoke success.
      }
    }
    clearSession()
  }, [clearSession])

  const resendVerification = useCallback(async (email: string): Promise<void> => {
    setError(null)
    try {
      await resendVerificationRequest(email)
    } catch (err) {
      const message = apiErrorMessage(err, "Could not resend the verification email.")
      setError(message)
      throw new Error(message)
    }
  }, [])

  const verifyEmail = useCallback(async (token: string): Promise<void> => {
    setError(null)
    try {
      await verifyEmailRequest(token)
      setUser((current) => {
        if (!current) return current
        const updated = { ...current, email_verified: true }
        localStorage.setItem(USER_STORAGE_KEY, JSON.stringify(updated))
        return updated
      })
    } catch (err) {
      const message = apiErrorMessage(err, "This verification link is invalid or has expired.")
      setError(message)
      throw new Error(message)
    }
  }, [])

  const forgotPassword = useCallback(async (email: string): Promise<void> => {
    setError(null)
    try {
      await forgotPasswordRequest(email)
    } catch (err) {
      const message = apiErrorMessage(err, "Could not send the reset email.")
      setError(message)
      throw new Error(message)
    }
  }, [])

  const resetPassword = useCallback(async (token: string, password: string): Promise<void> => {
    setError(null)
    try {
      await resetPasswordRequest(token, password)
    } catch (err) {
      const message = apiErrorMessage(err, "This reset link is invalid or has expired.")
      setError(message)
      throw new Error(message)
    }
  }, [])

  const completeOAuth = useCallback(
    async (tokens: AuthTokens): Promise<AuthUser> => {
      setIsLoading(true)
      setError(null)
      try {
        applyTokens(tokens)
        const me = await fetchMe(tokens.access_token)
        setUser(me)
        localStorage.setItem(USER_STORAGE_KEY, JSON.stringify(me))
        return me
      } catch (err) {
        clearSession()
        const message = apiErrorMessage(err, "Google sign-in failed.")
        setError(message)
        throw new Error(message)
      } finally {
        setIsLoading(false)
      }
    },
    [applyTokens, clearSession],
  )

  const clearError = useCallback(() => {
    setError(null)
    setPendingVerificationEmail(null)
  }, [])

  return (
    <AuthContext.Provider
      value={{
        user,
        isLoading,
        error,
        pendingVerificationEmail,
        login,
        register,
        logout,
        resendVerification,
        verifyEmail,
        forgotPassword,
        resetPassword,
        completeOAuth,
        clearError,
      }}
    >
      {children}
    </AuthContext.Provider>
  )
}
