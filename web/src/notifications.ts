import type { JobNotification, Location } from './types'

export function postedLabel(firstSeenAt: string, now: Date): string {
  const then = new Date(firstSeenAt)
  const thenMidnight = new Date(then.getFullYear(), then.getMonth(), then.getDate())
  const nowMidnight = new Date(now.getFullYear(), now.getMonth(), now.getDate())
  const days = Math.round((nowMidnight.getTime() - thenMidnight.getTime()) / 86_400_000)
  if (days <= 0) {
    return 'today'
  }
  if (days === 1) {
    return 'yesterday'
  }
  return `${days} days ago`
}

export function notificationText(
  notification: JobNotification,
  now: Date,
): { prefix: string | null; text: string } {
  return {
    prefix: notification.seen ? null : 'New job: ',
    text: `${notification.title} at ${notification.companyName} is posted ${postedLabel(notification.firstSeenAt, now)}`,
  }
}

export function sortNotifications(list: readonly JobNotification[]): JobNotification[] {
  return [...list].sort((a, b) => {
    if (a.seen !== b.seen) {
      return a.seen ? 1 : -1
    }
    const diff = new Date(b.firstSeenAt).getTime() - new Date(a.firstSeenAt).getTime()
    if (diff !== 0) {
      return diff
    }
    return b.jobId - a.jobId
  })
}

export function markSeen(
  list: readonly JobNotification[],
  jobIds: ReadonlySet<number>,
): JobNotification[] {
  return list.map((notification) =>
    jobIds.has(notification.jobId) ? { ...notification, seen: true } : notification,
  )
}

export function unseenJobIdsAt(location: Location, list: readonly JobNotification[]): number[] {
  const listed = new Set(
    location.jobs.filter((job) => job.isNew && !job.openApplication).map((job) => job.id),
  )
  return list
    .filter((notification) => !notification.seen && listed.has(notification.jobId))
    .map((notification) => notification.jobId)
}
