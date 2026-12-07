import { googleOAuthURL } from "@/services/auth.service"

export interface GoogleOAuthButtonProps {
  onGoogleClick?: () => void
}

export function GoogleOAuthButton({ onGoogleClick }: GoogleOAuthButtonProps) {
  const handleClick = () => {
    onGoogleClick?.()
    window.location.href = googleOAuthURL()
  }

  return (
    <button
      type="button"
      onClick={handleClick}
      className="w-full inline-flex items-center justify-center py-2.5 px-4 border border-gray-600 rounded-md text-sm font-medium text-gray-200 bg-gray-800 hover:bg-gray-700 focus:outline-none focus:ring-2 focus:ring-indigo-500"
    >
      <svg className="mr-2 h-5 w-5" viewBox="0 0 24 24" aria-hidden="true">
        <path
          fill="currentColor"
          d="M21.35 11.1H12v2.9h5.35c-.23 1.5-1.74 4.4-5.35 4.4-3.22 0-5.85-2.67-5.85-5.95S8.78 6.5 12 6.5c1.83 0 3.06.78 3.76 1.45l2.57-2.48C16.72 3.95 14.56 3 12 3 6.98 3 2.9 7.03 2.9 12S6.98 21 12 21c5.28 0 8.77-3.7 8.77-8.9 0-.6-.06-1.05-.14-1.5Z"
        />
      </svg>
      Continue with Google
    </button>
  )
}

export default GoogleOAuthButton
