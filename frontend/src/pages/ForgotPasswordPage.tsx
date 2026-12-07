import { useState } from "react"
import { Link } from "react-router-dom"
import { useAuth } from "@/context/AuthContext"

export default function ForgotPasswordPage() {
  const { forgotPassword, isLoading, error, clearError } = useAuth()
  const [email, setEmail] = useState("")
  const [sent, setSent] = useState(false)

  const onSubmit = async (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    clearError()
    try {
      await forgotPassword(email.trim())
      setSent(true)
    } catch {
      // Error is surfaced by AuthContext.
    }
  }

  return (
    <div className="min-h-screen bg-gray-950 text-gray-100 flex items-center justify-center p-4">
      <div className="w-full max-w-md space-y-6">
        <div>
          <h1 className="text-2xl font-bold text-center text-white">Forgot password</h1>
          <p className="text-sm text-gray-400 text-center">
            Enter your email and we'll send you a reset link.
          </p>
        </div>

        {error && (
          <div className="border border-red-500 bg-red-500/10 text-red-300 rounded-md p-3 text-sm text-center">
            {error}
          </div>
        )}

        {sent ? (
          <div className="border border-green-500 bg-green-500/10 text-green-300 rounded-md p-4 text-sm text-center space-y-3">
            <p>If that email is registered, a reset link has been sent.</p>
            <Link to="/login" className="underline">
              Back to sign in
            </Link>
          </div>
        ) : (
          <form onSubmit={onSubmit} className="space-y-4">
            <div>
              <label className="block text-sm font-medium text-gray-300 mb-2" htmlFor="email">
                Email
              </label>
              <input
                id="email"
                type="email"
                value={email}
                onChange={(event) => setEmail(event.target.value)}
                placeholder="you@email.com"
                className="w-full bg-gray-800 border border-gray-600 rounded-md px-3 py-2 focus:outline-none focus:border-indigo-500"
                required
                autoComplete="email"
              />
            </div>
            <button
              type="submit"
              disabled={isLoading}
              className="w-full py-2.5 px-4 rounded-md text-sm font-medium text-white bg-indigo-600 hover:bg-indigo-500 disabled:opacity-50"
            >
              {isLoading ? "Sending..." : "Send reset link"}
            </button>
          </form>
        )}

        <p className="text-center text-sm text-gray-400">
          Remembered it?{" "}
          <Link to="/login" className="text-indigo-400 hover:text-indigo-300">
            Sign in
          </Link>
        </p>
      </div>
    </div>
  )
}
