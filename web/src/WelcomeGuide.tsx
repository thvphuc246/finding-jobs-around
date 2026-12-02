import { useEffect, useRef, useState } from 'react'
import { readItem, writeItem } from './storage'

function XIcon() {
  return (
    <svg
      viewBox="0 0 24 24"
      width="16"
      height="16"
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
  )
}

function ArrowRightIcon() {
  return (
    <svg
      viewBox="0 0 24 24"
      width="16"
      height="16"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="M5 12h14" />
      <path d="m12 5 7 7-7 7" />
    </svg>
  )
}

function HelpIcon() {
  return (
    <svg
      viewBox="0 0 24 24"
      width="16"
      height="16"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <circle cx="12" cy="12" r="10" />
      <path d="M9.09 9a3 3 0 0 1 5.83 1c0 2-3 3-3 3" />
      <path d="M12 17h.01" />
    </svg>
  )
}

function MapPinnedIcon() {
  return (
    <svg
      viewBox="0 0 24 24"
      width="24"
      height="24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="M18 8c0 3.613-3.869 7.429-5.393 8.795a1 1 0 0 1-1.214 0C9.87 15.429 6 11.613 6 8a6 6 0 0 1 12 0" />
      <circle cx="12" cy="8" r="2" />
      <path d="M8.714 14h-3.71a1 1 0 0 0-.948.683l-2.004 6A1 1 0 0 0 3 22h18a1 1 0 0 0 .948-1.316l-2-6a1 1 0 0 0-.949-.684h-3.712" />
    </svg>
  )
}

function PointerIcon() {
  return (
    <svg
      viewBox="0 0 24 24"
      width="16"
      height="16"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="M14 4.1 12 6" />
      <path d="m5.1 8-2.9-.8" />
      <path d="m6 12-1.9 2" />
      <path d="M7.2 2.2 8 5.1" />
      <path d="M9.037 9.69a.498.498 0 0 1 .653-.653l11 4.5a.5.5 0 0 1-.074.949l-4.349 1.041a1 1 0 0 0-.74.739l-1.04 4.35a.5.5 0 0 1-.95.074z" />
    </svg>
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
            <MapPinnedIcon />
          </div>
          <p className="eyebrow">A quick guide</p>
          <h2 id="guide-title">Find your next place to do great work.</h2>
          <p className="guide-text">
            Every pin is an office of an IT company in the Technology Industries of Finland
            (Teknologiateollisuus) member list. Select a pin to see the company, its open jobs and
            its careers page. Numbered circles group nearby offices: select one to zoom in. Drag the
            map to look around and use the controls to zoom.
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
            No cookies or tracking.{' '}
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
