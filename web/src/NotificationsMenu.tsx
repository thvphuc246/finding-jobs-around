import { useEffect, useRef, useState } from 'react'
import { companyInitials, companyTone, groupNotifications, postedLabel } from './notifications'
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

function CheckCheckIcon() {
  return (
    <svg
      viewBox="0 0 24 24"
      width="14"
      height="14"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="M18 6 7 17l-5-5" />
      <path d="m22 10-7.5 7.5L13 16" />
    </svg>
  )
}

function BriefcaseIcon() {
  return (
    <svg
      viewBox="0 0 24 24"
      width="12"
      height="12"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="M12 12h.01" />
      <path d="M16 6V4a2 2 0 0 0-2-2h-4a2 2 0 0 0-2 2v2" />
      <path d="M22 13a18.15 18.15 0 0 1-20 0" />
      <rect width="20" height="14" x="2" y="6" rx="2" />
    </svg>
  )
}

function ChevronRightIcon() {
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
      <path d="m9 18 6-6-6-6" />
    </svg>
  )
}

function BellOffIcon() {
  return (
    <svg
      viewBox="0 0 24 24"
      width="20"
      height="20"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="M10.268 21a2 2 0 0 0 3.464 0" />
      <path d="M17 17H4a1 1 0 0 1-.74-1.673C4.59 13.956 6 12.499 6 8a6 6 0 0 1 .258-1.742" />
      <path d="m2 2 20 20" />
      <path d="M8.668 3.01A6 6 0 0 1 18 8c0 2.687.77 4.653 1.707 6.05" />
    </svg>
  )
}

function NotificationsPanel({
  hidden,
  notifications,
  unseen,
  now,
  onOpen,
  onClose,
  onMarkAllSeen,
}: {
  hidden: boolean
  notifications: JobNotification[]
  unseen: number
  now: Date
  onOpen: (notification: JobNotification) => void
  onClose: () => void
  onMarkAllSeen: () => void
}) {
  const [tab, setTab] = useState<'all' | 'unread'>('all')
  const visible =
    tab === 'unread' ? notifications.filter((notification) => !notification.seen) : notifications
  const groups = groupNotifications(visible, now)

  return (
    <div className="notifications-panel" hidden={hidden}>
      <div className="notifications-header">
        <div className="notifications-heading">
          <h2>Notifications</h2>
          {unseen > 0 ? <span className="notifications-count">{unseen} new</span> : null}
        </div>
        <button
          type="button"
          className="notifications-mark-all"
          disabled={unseen === 0}
          onClick={onMarkAllSeen}
        >
          <CheckCheckIcon />
          Mark all read
        </button>
      </div>
      <div className="notifications-tabs" role="tablist">
        <button
          type="button"
          role="tab"
          aria-selected={tab === 'all'}
          onClick={() => setTab('all')}
        >
          All
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={tab === 'unread'}
          onClick={() => setTab('unread')}
        >
          {unseen > 0 ? `Unread (${unseen})` : 'Unread'}
        </button>
      </div>
      <div className="notifications-list">
        {groups.length === 0 ? (
          <div className="notifications-empty">
            <span className="notifications-empty-icon">
              <BellOffIcon />
            </span>
            <p>No new jobs detected</p>
          </div>
        ) : (
          groups.map((group) => (
            <section key={group.label}>
              <h3 className="notifications-group">{group.label}</h3>
              <ul>
                {group.items.map((notification) => (
                  <li key={notification.jobId}>
                    <button
                      type="button"
                      className={
                        notification.seen ? 'notification-item' : 'notification-item is-unseen'
                      }
                      onClick={() => {
                        onClose()
                        onOpen(notification)
                      }}
                    >
                      <span
                        className={`notification-avatar tone-${companyTone(notification.companyName)}`}
                        aria-hidden="true"
                      >
                        {companyInitials(notification.companyName)}
                      </span>
                      <span className="notification-body">
                        <span className="notification-meta">
                          {notification.seen ? (
                            <span>{postedLabel(notification.firstSeenAt, now)}</span>
                          ) : (
                            <>
                              <strong>
                                <BriefcaseIcon />
                                New job
                              </strong>
                              <span>{`· ${postedLabel(notification.firstSeenAt, now)}`}</span>
                            </>
                          )}
                        </span>
                        <span className="notification-title">{notification.title}</span>
                        <span className="notification-company">{notification.companyName}</span>
                      </span>
                      <span className="notification-side">
                        <span
                          className={
                            notification.seen ? 'notification-dot' : 'notification-dot is-unseen'
                          }
                        />
                        <ChevronRightIcon />
                      </span>
                    </button>
                  </li>
                ))}
              </ul>
            </section>
          ))
        )}
      </div>
    </div>
  )
}

export default function NotificationsMenu({
  notifications,
  onOpen,
  onMarkAllSeen,
}: {
  notifications: JobNotification[]
  onOpen: (notification: JobNotification) => void
  onMarkAllSeen: () => void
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
        {unseen > 0 ? (
          <span className="notifications-badge" aria-hidden="true">
            {unseen > 9 ? '9+' : unseen}
          </span>
        ) : null}
      </button>
      <NotificationsPanel
        hidden={!open}
        notifications={notifications}
        unseen={unseen}
        now={now}
        onOpen={onOpen}
        onClose={() => setOpen(false)}
        onMarkAllSeen={onMarkAllSeen}
      />
    </div>
  )
}
