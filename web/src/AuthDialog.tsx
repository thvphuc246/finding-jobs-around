import { type FormEvent, useEffect, useRef, useState } from 'react'
import { login, signup } from './api'
import type { User } from './types'

type Mode = 'login' | 'signup'

export default function AuthDialog({
  open,
  onClose,
  onAuthenticated,
}: {
  open: boolean
  onClose: () => void
  onAuthenticated: (user: User) => void
}) {
  const [mode, setMode] = useState<Mode>('login')
  const [pending, setPending] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const dialogRef = useRef<HTMLDialogElement>(null)

  useEffect(() => {
    const dialog = dialogRef.current
    if (!dialog) {
      return
    }
    if (open && !dialog.open) {
      dialog.showModal()
    }
    if (!open && dialog.open) {
      dialog.close()
    }
  }, [open])

  const handleClose = () => {
    setError(null)
    onClose()
  }

  const switchMode = (next: Mode) => {
    setMode(next)
    setError(null)
  }

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (pending) {
      return
    }
    const data = new FormData(event.currentTarget)
    const password = String(data.get('password') ?? '')
    setPending(true)
    setError(null)
    const result =
      mode === 'login'
        ? await login({ login: String(data.get('login') ?? ''), password })
        : await signup({
            username: String(data.get('username') ?? ''),
            email: String(data.get('email') ?? ''),
            password,
          })
    setPending(false)
    if (result.kind === 'ok') {
      onAuthenticated(result.user)
    } else {
      setError(result.message)
    }
  }

  return (
    <dialog
      ref={dialogRef}
      className="guide auth"
      aria-labelledby="auth-title"
      onClose={handleClose}
    >
      <div className="guide-bar" />
      <button type="button" className="guide-close" aria-label="Close" onClick={onClose}>
        <svg
          viewBox="0 0 24 24"
          width={16}
          height={16}
          fill="none"
          stroke="currentColor"
          strokeWidth="2"
          strokeLinecap="round"
          strokeLinejoin="round"
          aria-hidden="true"
        >
          <path d="M18 6 6 18" />
          <path d="m6 6 12 12" />
        </svg>
      </button>
      <div className="guide-body">
        <h2 id="auth-title">{mode === 'login' ? 'Log in' : 'Sign up'}</h2>
        <form key={mode} onSubmit={submit}>
          {mode === 'login' ? (
            <label className="auth-field">
              <span>Email or username</span>
              <input name="login" autoComplete="username" required />
            </label>
          ) : (
            <>
              <label className="auth-field">
                <span>Username</span>
                <input name="username" autoComplete="username" required />
              </label>
              <label className="auth-field">
                <span>Email</span>
                <input name="email" type="email" autoComplete="email" required />
              </label>
            </>
          )}
          <label className="auth-field">
            <span>Password</span>
            <input
              name="password"
              type="password"
              autoComplete={mode === 'login' ? 'current-password' : 'new-password'}
              required
            />
          </label>
          {error === null ? null : (
            <p className="auth-error" role="alert">
              {error}
            </p>
          )}
          <button type="submit" className="button-primary" disabled={pending} aria-busy={pending}>
            {mode === 'login' ? 'Log in' : 'Sign up'}
          </button>
        </form>
        <p className="auth-switch">
          {mode === 'login' ? 'No account? ' : 'Already have an account? '}
          <button type="button" onClick={() => switchMode(mode === 'login' ? 'signup' : 'login')}>
            {mode === 'login' ? 'Sign up' : 'Log in'}
          </button>
        </p>
      </div>
    </dialog>
  )
}
