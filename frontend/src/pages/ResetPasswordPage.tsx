import { useState } from "react"
import { Link, useNavigate, useSearchParams } from "react-router-dom"
import { useAuth } from "@/context/AuthContext"

export default function ResetPasswordPage() {
  const [searchParams] = useSearchParams()
  const navigate = useNavigate()
  const { resetPassword, isLoading, error, clearError } = useAuth()
  const [password, setPassword] = useState("")
  const [confirmPassword, setConfirmPassword] = useState("")
  const [localError, setLocalError] = useState<string | null>(null)
  const [done, setDone] = useState(false)

  const token = searchParams.get("token")

  const onSubmit = async (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    clearError()
    setLocalError(null)

    if (!token) {
      setLocalError("This reset link is missing a token.")
      return
    }
    if (password.length < 8) {
      setLocalError("Password must be at least 8 characters.")
      return
    }
    if (password !== confirmPassword) {
      setLocalError("Passwords do not match.")
      return
    }

    try {
      await resetPassword(token, password)
      setDone(true)
      setTimeout(() => navigate("/login"), 2000)
    } catch {
      // Error is surfaced by AuthContext.
    }
  }

  const shownError = localError || error

  return (
    <div className="min-h-screen bg-gray-950 text-gray-100 flex items-center justify-center p-4">
      <div className="w-full max-w-md space-y-6">
        <div>
          <h1 className="text-2xl font-bold text-center text-white">Reset password</h1>
          <p className="text-sm text-gray-400 text-center">Choose a new password for your account.</p>
        </div>

        {shownError && (
          <div className="border border-red-500 bg-red-500/10 text-red-300 rounded-md p-3 text-sm text-center">
            {shownError}
          </div>
        )}

        {done ? (
          <div className="border border-green-500 bg-green-500/10 text-green-300 rounded-md p-4 text-sm text-center">
            Password updated. Redirecting to sign in...
          </div>
        ) : (
          <form onSubmit={onSubmit} className="space-y-4">
            <div>
              <label className="block text-sm font-medium text-gray-300 mb-2" htmlFor="password">
                New password
              </label>
              <input
                id="password"
                type="password"
                value={password}
                onChange={(event) => setPassword(event.target.value)}
                className="w-full bg-gray-800 border border-gray-600 rounded-md px-3 py-2 focus:outline-none focus:border-indigo-500"
                required
                minLength={8}
                autoComplete="new-password"
              />
            </div>
            <div>
              <label className="block text-sm font-medium text-gray-300 mb-2" htmlFor="confirm">
                Confirm password
              </label>
              <input
                id="confirm"
                type="password"
                value={confirmPassword}
                onChange={(event) => setConfirmPassword(event.target.value)}
                className="w-full bg-gray-800 border border-gray-600 rounded-md px-3 py-2 focus:outline-none focus:border-indigo-500"
                required
                minLength={8}
                autoComplete="new-password"
              />
            </div>
            <button
              type="submit"
              disabled={isLoading || !token}
              className="w-full py-2.5 px-4 rounded-md text-sm font-medium text-white bg-indigo-600 hover:bg-indigo-500 disabled:opacity-50"
            >
              {isLoading ? "Updating..." : "Update password"}
            </button>
          </form>
        )}

        <p className="text-center text-sm text-gray-400">
          <Link to="/login" className="text-indigo-400 hover:text-indigo-300">
            Back to sign in
          </Link>
        </p>
      </div>
    </div>
  )
}
