import { useState } from "react"
import { useAuth } from "@/context/AuthContext"
import { useNavigate, Link } from "react-router-dom"

export default function HomePage() {
  const { user, isLoading, logout, resendVerification } = useAuth()
  const navigate = useNavigate()
  const [resendState, setResendState] = useState<"idle" | "sending" | "sent" | "error">("idle")

  if (isLoading) {
    return (
      <div className="min-h-screen bg-gray-950 text-gray-100 flex items-center justify-center p-4">
        <div className="text-center">
          <div className="mx-auto mb-3 h-8 w-8 animate-spin rounded-full border-2 border-gray-600 border-t-indigo-500" />
          <p>Loading...</p>
        </div>
      </div>
    )
  }

  if (user) {
    const handleResend = async () => {
      setResendState("sending")
      try {
        await resendVerification(user.email)
        setResendState("sent")
      } catch {
        setResendState("error")
      }
    }

    return (
      <div className="min-h-screen bg-gray-950 text-gray-100 flex items-center justify-center p-4">
        <div className="w-full max-w-lg text-center space-y-4">
          <h2 className="text-2xl font-bold text-white">Welcome, {user.name}</h2>
          <p className="text-gray-400">You're logged into Pikyon</p>

          {!user.email_verified && (
            <div className="border border-yellow-600 bg-yellow-500/10 text-yellow-200 rounded-md p-4 text-sm space-y-2">
              <p>Your email is not verified yet. Check your inbox for the verification link.</p>
              <button
                onClick={handleResend}
                disabled={resendState === "sending"}
                className="underline disabled:opacity-50"
              >
                {resendState === "sending" ? "Sending..." : "Resend verification email"}
              </button>
              {resendState === "sent" && <p>Verification email sent.</p>}
              {resendState === "error" && <p>Could not send the email. Try again later.</p>}
            </div>
          )}

          <button
            onClick={async () => {
              await logout()
              navigate("/login")
            }}
            className="mt-4 py-2 px-4 border border-gray-500 rounded-md text-sm text-gray-300 hover:bg-gray-700"
          >
            Logout
          </button>
        </div>
      </div>
    )
  }

  return (
    <div className="min-h-screen bg-gray-950 text-gray-100 flex items-center justify-center p-4">
      <div className="text-center">
        <h3 className="text-xl font-bold text-white">Pikyon</h3>
        <p className="text-gray-400">A memory-sharing community</p>
        <div className="mt-6">
          <Link
            to="/login"
            className="inline-block py-2 px-4 border border-gray-500 rounded-md text-sm text-gray-300 hover:bg-gray-700"
          >
            Sign in
          </Link>
          <Link
            to="/register"
            className="inline-block py-2 px-4 border border-indigo-500 rounded-md text-sm text-indigo-400 hover:bg-indigo-500/10 ml-3"
          >
            Sign up
          </Link>
        </div>
      </div>
    </div>
  )
}
