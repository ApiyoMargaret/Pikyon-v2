import { Input } from "@/components/ui/Input"
import { useForm } from "react-hook-form"
import { z } from "zod"
import { zodResolver } from "@hookform/resolvers/zod"
import { useNavigate } from "react-router-dom"
import { GoogleOAuthButton } from "./GoogleOAuthButton"
import { useAuth } from "@/context/AuthContext"

const loginSchema = z.object({
  email: z.string().email("Please enter a valid email"),
  password: z.string().min(1, "Password is required"),
})

type LoginFormValues = z.infer<typeof loginSchema>

export interface LoginFormProps {
  onLogin?: () => void
}

export default function LoginForm({ onLogin }: LoginFormProps) {
  const { login, isLoading } = useAuth()
  const navigate = useNavigate()

  const { register, handleSubmit, formState } = useForm<LoginFormValues>({
    resolver: zodResolver(loginSchema),
    defaultValues: {
      email: "",
      password: "",
    },
  })

  const onSubmit = async (data: LoginFormValues) => {
    try {
      await login(data.email, data.password)
      onLogin?.()
      navigate("/")
    } catch {
      // The AuthContext exposes the human-readable error to the page.
    }
  }

  return (
    <div className="space-y-6">
      <form onSubmit={handleSubmit(onSubmit)} className="space-y-4">
        <div>
          <label className="block text-sm font-medium text-gray-300 mb-2" htmlFor="email">
            Email
          </label>
          <Input
            id="email"
            type="email"
            placeholder="you@email.com"
            autoComplete="email"
            {...register("email")}
          />
          {formState.errors.email && (
            <p className="text-sm text-red-400 mt-1">{formState.errors.email.message}</p>
          )}
        </div>

        <div>
          <label className="block text-sm font-medium text-gray-300 mb-2" htmlFor="password">
            Password
          </label>
          <Input
            id="password"
            type="password"
            placeholder="••••••••"
            autoComplete="current-password"
            {...register("password")}
          />
          {formState.errors.password && (
            <p className="text-sm text-red-400 mt-1">{formState.errors.password.message}</p>
          )}
        </div>

        <button
          type="submit"
          disabled={isLoading || formState.isSubmitting}
          className="w-full flex items-center justify-center py-2.5 px-4 border border-transparent rounded-md shadow-sm text-sm font-medium text-white bg-indigo-600 hover:bg-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-500 focus:ring-offset-2 disabled:opacity-50 disabled:cursor-not-allowed"
        >
          {isLoading || formState.isSubmitting ? "Signing in..." : "Sign in"}
        </button>
      </form>

      <div className="flex items-center gap-3 text-sm text-gray-400">
        <span className="h-px flex-1 bg-gray-700" />
        <span>or continue with</span>
        <span className="h-px flex-1 bg-gray-700" />
      </div>

      <GoogleOAuthButton />

      <div className="text-center text-sm text-gray-400">
        <a href="/forgot-password" className="underline">
          Forgot password?
        </a>
      </div>
    </div>
  )
}
