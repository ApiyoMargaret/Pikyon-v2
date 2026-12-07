import React, { forwardRef } from "react"

export interface InputProps extends React.InputHTMLAttributes<HTMLInputElement> {}

export const Input = forwardRef<HTMLInputElement, InputProps>(
  ({ className = "", ...props }, ref) => {
    return (
      <input
        ref={ref}
        className={
          "w-full bg-gray-700 border border-gray-500 rounded-md px-3 py-2 text-gray-100 placeholder-gray-400 focus:outline-none focus:border-indigo-500 " +
          className
        }
        {...props}
      />
    )
  },
)

Input.displayName = "Input"

export default Input
