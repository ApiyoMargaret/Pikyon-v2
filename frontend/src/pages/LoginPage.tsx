import { useState } from "react"
import { useNavigate, useSearchParams } from "react-router-dom"
import { useAuth } from "@/context/AuthContext"
import LoginForm from "@/features/auth/LoginForm"

export default function LoginPage() {
  const navigate = useNavigate()
  const [searchParams] = useSearchParams()
  const { error, pendingVerificationEmail, resendVerification } = useAuth()
  const oauthError = searchParams.get("error")
  const [resendState, setResendState] = useState<"idle" | "sending" | "sent">("idle")

  const handleResend = async () => {
    if (!pendingVerificationEmail) return
    setResendState("sending")
    try {
      await resendVerification(pendingVerificationEmail)
      setResendState("sent")
    } catch {
      // Error is surfaced by AuthContext.
      setResendState("idle")
    }
  }

  return (
    <div className="min-h-screen bg-gray-950 text-gray-100 flex items-center justify-center p-4">
      <div className="w-full max-w-md space-y-6">
        <div>
          <h2 className="text-2xl font-bold tracking-tight text-center text-white">Sign in</h2>
          <p className="text-sm text-gray-400 text-center">Log in to your Pikyon account</p>
        </div>

        {(error || oauthError) && (
          <div className="border border-red-500 bg-red-500/10 text-red-300 p-3 rounded-md text-sm text-center">
            {error || oauthError}
            {pendingVerificationEmail && (
              <div className="mt-3 space-y-2">
                {resendState === "sent" ? (
                  <p className="text-green-300">
                    Verification email requested. Check your inbox (and spam folder).
                  </p>
                ) : (
                  <button
                    type="button"
                    onClick={handleResend}
                    disabled={resendState === "sending"}
                    className="underline text-indigo-300 hover:text-indigo-200 disabled:opacity-50"
                  >
                    {resendState === "sending"
                      ? "Sending..."
                      : `Resend verification to ${pendingVerificationEmail}`}
                  </button>
                )}
              </div>
            )}
          </div>
        )}

        <LoginForm onLogin={() => navigate("/")} />

        <p className="text-center text-sm text-gray-400">
          Don't have an account?{" "}
          <a href="/register" className="font-medium text-indigo-400 hover:text-indigo-300">
            Sign up
          </a>
        </p>
      </div>
    </div>
  )
}
