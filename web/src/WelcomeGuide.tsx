import { type ReactNode, useEffect, useRef, useState } from 'react'
import BrandMark from './BrandMark'
import { readItem, writeItem } from './storage'

function Icon({ size = 16, children }: { size?: number; children: ReactNode }) {
  return (
    <svg
      viewBox="0 0 24 24"
      width={size}
      height={size}
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      {children}
    </svg>
  )
}

function XIcon() {
  return (
    <Icon>
      <path d="M18 6 6 18" />
      <path d="m6 6 12 12" />
    </Icon>
  )
}

function ArrowRightIcon() {
  return (
    <Icon>
      <path d="M5 12h14" />
      <path d="m12 5 7 7-7 7" />
    </Icon>
  )
}

function HelpIcon() {
  return (
    <Icon>
      <circle cx="12" cy="12" r="10" />
      <path d="M9.09 9a3 3 0 0 1 5.83 1c0 2-3 3-3 3" />
      <path d="M12 17h.01" />
    </Icon>
  )
}

function PointerIcon() {
  return (
    <Icon>
      <path d="M14 4.1 12 6" />
      <path d="m5.1 8-2.9-.8" />
      <path d="m6 12-1.9 2" />
      <path d="M7.2 2.2 8 5.1" />
      <path d="M9.037 9.69a.498.498 0 0 1 .653-.653l11 4.5a.5.5 0 0 1-.074.949l-4.349 1.041a1 1 0 0 0-.74.739l-1.04 4.35a.5.5 0 0 1-.95.074z" />
    </Icon>
  )
}

export default function WelcomeGuide({
  onChangeStorageChoice,
}: {
  onChangeStorageChoice: () => void
}) {
  const [open, setOpen] = useState(() => readItem('welcome-dismissed') !== 'true')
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

  const dismiss = () => {
    writeItem('welcome-dismissed', 'true')
    setOpen(false)
  }

  const changeStorageChoice = () => {
    onChangeStorageChoice()
    dismiss()
  }

  return (
    <>
      <dialog ref={dialogRef} className="guide" aria-labelledby="guide-title" onClose={dismiss}>
        <div className="guide-bar" />
        <button type="button" className="guide-close" aria-label="Close guide" onClick={dismiss}>
          <XIcon />
        </button>
        <div className="guide-body">
          <div className="guide-icon">
            <BrandMark size={32} />
          </div>
          <p className="eyebrow">A quick guide</p>
          <h2 id="guide-title">Find your next place to do great work.</h2>
          <p className="guide-text">
            Every pin is an office of an IT company in the Technology Industries of Finland
            (Teknologiateollisuus) member list. Use the dropdown under the search box to switch
            between Teknologiateollisuus members and TheHub startups. Select a pin to see the
            company, its open jobs and its careers page. Numbered circles group nearby offices:
            select one to zoom in. Drag the map to look around and use the controls to zoom. Use
            Skills to show only jobs that ask for at least one of the technologies you pick. Log in
            and fill in your job profile to see how well each job suits you.
          </p>
          <div className="guide-tip">
            <PointerIcon />
            <span>Start with any green pin: those companies are hiring.</span>
          </div>
          <button type="button" className="button-primary" onClick={dismiss}>
            Start exploring
            <ArrowRightIcon />
          </button>
          <p className="guide-privacy">
            No tracking. A login cookie is set only when you log in.{' '}
            <button type="button" onClick={changeStorageChoice}>
              Change storage choice
            </button>
          </p>
        </div>
      </dialog>
      <button type="button" className="guide-open" onClick={() => setOpen(true)}>
        <HelpIcon />
        Map guide
      </button>
    </>
  )
}
