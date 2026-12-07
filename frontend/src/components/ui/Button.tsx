import React, { forwardRef } from "react"

export interface ButtonProps extends React.ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: "primary" | "secondary" | "ghost"
}

const variants: Record<NonNullable<ButtonProps["variant"]>, string> = {
  primary:
    "bg-indigo-600 text-white hover:bg-indigo-500 border border-transparent",
  secondary:
    "bg-gray-700 text-gray-100 hover:bg-gray-600 border border-gray-500",
  ghost:
    "bg-transparent text-gray-300 hover:bg-gray-700 border border-transparent",
}

export const Button = forwardRef<HTMLButtonElement, ButtonProps>(
  ({ className = "", variant = "primary", ...props }, ref) => {
    return (
      <button
        ref={ref}
        className={
          "inline-flex items-center justify-center py-2.5 px-4 rounded-md text-sm font-medium focus:outline-none focus:ring-2 focus:ring-indigo-500 focus:ring-offset-2 disabled:opacity-50 disabled:cursor-not-allowed " +
          variants[variant] +
          " " +
          className
        }
        {...props}
      />
    )
  },
)

Button.displayName = "Button"

export default Button
