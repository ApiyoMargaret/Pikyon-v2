import { useEffect, useState } from "react"
import { Route, Routes, useNavigate } from "react-router-dom"
import LoginPage from "@/pages/LoginPage"
import RegisterPage from "@/pages/RegisterPage"
import HomePage from "@/pages/HomePage"
import VerifyEmailPage from "@/pages/VerifyEmailPage"
import ForgotPasswordPage from "@/pages/ForgotPasswordPage"
import ResetPasswordPage from "@/pages/ResetPasswordPage"
import { useAuth } from "@/context/AuthContext"

function OAuthCallbackPage() {
  const { completeOAuth } = useAuth()
  const navigate = useNavigate()
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    const raw = window.location.hash.replace(/^#/, "")
    const params = new URLSearchParams(raw)

    // Remove tokens from the address bar/history as soon as they are read.
    window.history.replaceState(null, "", window.location.pathname)

    const accessToken = params.get("access_token")
    const refreshToken = params.get("refresh_token")

    if (!accessToken || !refreshToken) {
      setError("Google did not return valid credentials. Please try again.")
      return
    }

    completeOAuth({
      access_token: accessToken,
      refresh_token: refreshToken,
      expires_at: params.get("expires_at") ?? "",
    })
      .then(() => navigate("/", { replace: true }))
      .catch((err: Error) => setError(err.message))
  }, [completeOAuth, navigate])

  return (
    <div className="min-h-screen bg-gray-950 text-gray-100 flex items-center justify-center p-4">
      <div className="w-full max-w-md space-y-4 text-center">
        {error ? (
          <>
            <p className="text-red-300">{error}</p>
            <a href="/login" className="inline-block underline text-indigo-400">
              Back to sign in
            </a>
          </>
        ) : (
          <>
            <div className="mx-auto h-8 w-8 animate-spin rounded-full border-2 border-gray-600 border-t-indigo-500" />
            <p className="text-gray-300">Completing Google sign-in...</p>
          </>
        )}
      </div>
    </div>
  )
}

export default function App() {
  return (
    <Routes>
      <Route path="/" element={<HomePage />} />
      <Route path="/login" element={<LoginPage />} />
      <Route path="/register" element={<RegisterPage />} />
      <Route path="/verify-email" element={<VerifyEmailPage />} />
      <Route path="/forgot-password" element={<ForgotPasswordPage />} />
      <Route path="/reset-password" element={<ResetPasswordPage />} />
      <Route path="/auth/callback" element={<OAuthCallbackPage />} />
    </Routes>
  )
}
