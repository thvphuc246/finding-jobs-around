import { type FormEvent, useEffect, useRef, useState } from 'react'
import { deleteAccount, logout } from './api'
import type { Auth } from './types'

export default function AccountMenu({
  auth,
  onOpenAuth,
  onLoggedOut,
  onShowFavourites,
  onShowProfile,
}: {
  auth: Auth
  onOpenAuth: () => void
  onLoggedOut: () => void
  onShowFavourites: () => void
  onShowProfile: () => void
}) {
  const [open, setOpen] = useState(false)
  const [deleting, setDeleting] = useState(false)
  const [pending, setPending] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const dialogRef = useRef<HTMLDialogElement>(null)

  useEffect(() => {
    const dialog = dialogRef.current
    if (!dialog) {
      return
    }
    if (deleting && !dialog.open) {
      dialog.showModal()
    }
    if (!deleting && dialog.open) {
      dialog.close()
    }
  }, [deleting])

  const signOut = async () => {
    setOpen(false)
    await logout()
    onLoggedOut()
  }

  const chooseDelete = () => {
    setOpen(false)
    setError(null)
    setDeleting(true)
  }

  const closeDelete = () => {
    setDeleting(false)
    setError(null)
  }

  const submitDelete = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (pending) {
      return
    }
    const data = new FormData(event.currentTarget)
    setPending(true)
    setError(null)
    const result = await deleteAccount(String(data.get('password') ?? ''))
    setPending(false)
    if (result === 'ok') {
      closeDelete()
      onLoggedOut()
      return
    }
    setError(
      result === 'wrong-password'
        ? 'Password is wrong.'
        : result === 'too-many-attempts'
          ? 'Too many failed attempts. Try again in 15 minutes.'
          : 'Something went wrong. Try again.',
    )
  }

  if (auth.kind === 'loading') {
    return null
  }
  if (auth.kind === 'anonymous') {
    return (
      <button type="button" className="account-button" onClick={onOpenAuth}>
        Log in
      </button>
    )
  }

  return (
    <>
      <div className="account">
        <button
          type="button"
          className="account-button"
          aria-expanded={open}
          aria-haspopup="menu"
          onClick={() => setOpen((value) => !value)}
        >
          {auth.user.username}
        </button>
        <div className="account-menu" role="menu" hidden={!open}>
          <button
            type="button"
            role="menuitem"
            onClick={() => {
              setOpen(false)
              onShowProfile()
            }}
          >
            Job profile
          </button>
          <button
            type="button"
            role="menuitem"
            onClick={() => {
              setOpen(false)
              onShowFavourites()
            }}
          >
            Favourites
          </button>
          <button type="button" role="menuitem" onClick={signOut}>
            Log out
          </button>
          <button type="button" role="menuitem" onClick={chooseDelete}>
            Delete account
          </button>
        </div>
      </div>
      <dialog
        ref={dialogRef}
        className="guide auth"
        aria-labelledby="delete-title"
        onClose={closeDelete}
      >
        <div className="guide-body">
          <h2 id="delete-title">Delete your account?</h2>
          <p className="guide-text">You'll be logged out.</p>
          <form onSubmit={submitDelete}>
            <label className="auth-field">
              <span>Password</span>
              <input name="password" type="password" autoComplete="current-password" required />
            </label>
            {error === null ? null : (
              <p className="auth-error" role="alert">
                {error}
              </p>
            )}
            <div className="auth-actions">
              <button type="button" className="button-secondary" onClick={closeDelete}>
                Cancel
              </button>
              <button
                type="submit"
                className="button-destructive"
                disabled={pending}
                aria-busy={pending}
              >
                Delete
              </button>
            </div>
          </form>
        </div>
      </dialog>
    </>
  )
}
