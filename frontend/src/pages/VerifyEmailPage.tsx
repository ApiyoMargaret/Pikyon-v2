import { useEffect, useRef, useState } from "react"
import { Link, useSearchParams } from "react-router-dom"
import { useAuth } from "@/context/AuthContext"

type Status = "pending" | "success" | "error"

export default function VerifyEmailPage() {
  const [searchParams] = useSearchParams()
  const { verifyEmail } = useAuth()
  const [status, setStatus] = useState<Status>("pending")
  const [message, setMessage] = useState("Verifying your email...")
  const started = useRef(false)

  useEffect(() => {
    if (started.current) return
    started.current = true

    const token = searchParams.get("token")
    if (!token) {
      setStatus("error")
      setMessage("This link is missing a verification token.")
      return
    }

    verifyEmail(token)
      .then(() => {
        setStatus("success")
        setMessage("Your email has been verified. You can sign in now.")
      })
      .catch((error: Error) => {
        setStatus("error")
        setMessage(error.message)
      })
  }, [searchParams, verifyEmail])

  const tone =
    status === "success"
      ? "border-green-500 bg-green-500/10 text-green-300"
      : status === "error"
        ? "border-red-500 bg-red-500/10 text-red-300"
        : "border-gray-600 bg-gray-800 text-gray-300"

  return (
    <div className="min-h-screen bg-gray-950 text-gray-100 flex items-center justify-center p-4">
      <div className="w-full max-w-md space-y-6 text-center">
        <h1 className="text-2xl font-bold text-white">Email verification</h1>
        <div className={`border rounded-md p-4 text-sm ${tone}`}>{message}</div>
        <Link
          to="/login"
          className="inline-block py-2.5 px-4 rounded-md text-sm font-medium text-white bg-indigo-600 hover:bg-indigo-500"
        >
          Go to sign in
        </Link>
      </div>
    </div>
  )
}
