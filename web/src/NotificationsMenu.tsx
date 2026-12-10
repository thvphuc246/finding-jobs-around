import { useEffect, useRef, useState } from 'react'
import { notificationText, sortNotifications } from './notifications'
import type { JobNotification } from './types'

function BellIcon() {
  return (
    <svg
      viewBox="0 0 24 24"
      width="18"
      height="18"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9" />
      <path d="M10.3 21a1.94 1.94 0 0 0 3.4 0" />
    </svg>
  )
}

export default function NotificationsMenu({
  notifications,
  onOpen,
}: {
  notifications: JobNotification[]
  onOpen: (notification: JobNotification) => void
}) {
  const [open, setOpen] = useState(false)
  const wrapperRef = useRef<HTMLDivElement>(null)
  const unseen = notifications.filter((notification) => !notification.seen).length
  const label = unseen > 0 ? `Notifications, ${unseen} unseen` : 'Notifications'
  const now = new Date()

  useEffect(() => {
    if (!open) {
      return
    }
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        setOpen(false)
      }
    }
    const handlePointerDown = (event: PointerEvent) => {
      const wrapper = wrapperRef.current
      if (wrapper && event.target instanceof Node && !wrapper.contains(event.target)) {
        setOpen(false)
      }
    }
    document.addEventListener('keydown', handleKeyDown)
    document.addEventListener('pointerdown', handlePointerDown)
    return () => {
      document.removeEventListener('keydown', handleKeyDown)
      document.removeEventListener('pointerdown', handlePointerDown)
    }
  }, [open])

  return (
    <div className="account" ref={wrapperRef}>
      <button
        type="button"
        className="account-button theme-toggle notifications-button"
        aria-label={label}
        title={label}
        aria-expanded={open}
        aria-haspopup="true"
        onClick={() => setOpen((value) => !value)}
      >
        <BellIcon />
        {unseen > 0 ? <span className="notifications-dot" /> : null}
      </button>
      {open ? (
        <div className="account-menu notifications-panel">
          {notifications.length === 0 ? (
            <p className="notifications-empty">No new jobs detected</p>
          ) : (
            <ul>
              {sortNotifications(notifications).map((notification) => {
                const { prefix, text } = notificationText(notification, now)
                return (
                  <li key={notification.jobId}>
                    <button
                      type="button"
                      onClick={() => {
                        setOpen(false)
                        onOpen(notification)
                      }}
                    >
                      {prefix ? <strong>{prefix}</strong> : null}
                      {text}
                    </button>
                  </li>
                )
              })}
            </ul>
          )}
        </div>
      ) : null}
    </div>
  )
}
