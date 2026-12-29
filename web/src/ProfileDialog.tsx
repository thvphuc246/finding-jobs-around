import { type FormEvent, useEffect, useId, useRef, useState } from 'react'
import { deleteProfile, saveProfile } from './api'
import { FIELDS, LEVELS } from './grade'
import type { Profile, ProfileData } from './types'

export type ProfileState =
  | { kind: 'loading' }
  | { kind: 'error' }
  | { kind: 'ready'; data: ProfileData }

export default function ProfileDialog({
  open,
  profileState,
  onClose,
  onRetry,
  onSaved,
  onRemoved,
}: {
  open: boolean
  profileState: ProfileState
  onClose: () => void
  onRetry: () => void
  onSaved: (profile: Profile) => void
  onRemoved: () => void
}) {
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

  return (
    <dialog
      ref={dialogRef}
      className="guide auth"
      aria-labelledby="profile-title"
      onClose={onClose}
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
        <h2 id="profile-title">Job profile</h2>
        <p className="guide-text">
          Pick your field, level and skills. Every open Job then gets a grade from A (strong match)
          to D (no connection). Your profile is saved to your account and is not shared.
        </p>
        {open && profileState.kind === 'loading' ? (
          <p className="guide-text" role="status">
            Loading profile…
          </p>
        ) : null}
        {open && profileState.kind === 'error' ? (
          <div>
            <p className="auth-error" role="alert">
              Your profile could not be loaded.
            </p>
            <div className="auth-actions">
              <button type="button" className="button-secondary" onClick={onRetry}>
                Retry
              </button>
            </div>
          </div>
        ) : null}
        {open && profileState.kind === 'ready' ? (
          <ProfileForm
            profile={profileState.data.profile}
            skills={profileState.data.skills}
            onSaved={onSaved}
            onRemoved={onRemoved}
          />
        ) : null}
      </div>
    </dialog>
  )
}

function ProfileForm({
  profile,
  skills,
  onSaved,
  onRemoved,
}: {
  profile: Profile | null
  skills: string[]
  onSaved: (profile: Profile) => void
  onRemoved: () => void
}) {
  const headingId = useId()
  const [field, setField] = useState(profile?.field ?? '')
  const [level, setLevel] = useState(profile?.level ?? '')
  const [picked, setPicked] = useState<Set<string>>(() => new Set(profile?.skills ?? []))
  const [search, setSearch] = useState('')
  const [pending, setPending] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const term = search.trim().toLowerCase()
  const visibleSkills = skills.filter((skill) => skill.toLowerCase().includes(term))

  const toggleSkill = (skill: string) => {
    setPicked((current) => {
      const next = new Set(current)
      if (next.has(skill)) {
        next.delete(skill)
      } else {
        next.add(skill)
      }
      return next
    })
  }

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (pending || picked.size === 0) {
      return
    }
    const next = { field, level, skills: [...picked] }
    setPending(true)
    setError(null)
    const result = await saveProfile(next)
    setPending(false)
    if (result === null) {
      onSaved(next)
    } else {
      setError(result)
    }
  }

  const remove = async () => {
    if (pending) {
      return
    }
    setPending(true)
    setError(null)
    const ok = await deleteProfile()
    setPending(false)
    if (ok) {
      onRemoved()
    } else {
      setError('Something went wrong. Try again.')
    }
  }

  return (
    <form onSubmit={submit}>
      <label className="auth-field">
        <span>Field</span>
        <select
          className="controls-source"
          value={field}
          onChange={(event) => setField(event.target.value)}
          required
        >
          <option value="" disabled>
            Choose…
          </option>
          {FIELDS.map((option) => (
            <option key={option.id} value={option.id}>
              {option.label}
            </option>
          ))}
        </select>
      </label>
      <label className="auth-field">
        <span>Level</span>
        <select
          className="controls-source"
          value={level}
          onChange={(event) => setLevel(event.target.value)}
          required
        >
          <option value="" disabled>
            Choose…
          </option>
          {LEVELS.map((option) => (
            <option key={option.id} value={option.id}>
              {option.label}
            </option>
          ))}
        </select>
      </label>
      <input
        type="search"
        className="controls-search profile-search"
        placeholder="Search skills"
        aria-label="Search skills"
        value={search}
        onChange={(event) => setSearch(event.target.value)}
        onKeyDown={(event) => {
          if (event.key === 'Enter') {
            event.preventDefault()
          }
        }}
      />
      <fieldset className="profile-skills" aria-labelledby={headingId}>
        <p id={headingId} className="profile-skills-heading">
          Skills ({picked.size})
        </p>
        {visibleSkills.length === 0 ? (
          <p className="controls-skills-empty">No skills found</p>
        ) : (
          <div className="controls-skills-list">
            {visibleSkills.map((skill) => (
              <label key={skill}>
                <input
                  type="checkbox"
                  checked={picked.has(skill)}
                  onChange={() => toggleSkill(skill)}
                />
                {skill}
              </label>
            ))}
          </div>
        )}
      </fieldset>
      {error === null ? null : (
        <p className="auth-error" role="alert">
          {error}
        </p>
      )}
      <div className="auth-actions">
        {profile === null ? null : (
          <button type="button" className="button-secondary" onClick={remove} disabled={pending}>
            Remove profile
          </button>
        )}
        <button
          type="submit"
          className="button-primary"
          disabled={pending || picked.size === 0}
          aria-busy={pending}
        >
          Save
        </button>
      </div>
    </form>
  )
}
