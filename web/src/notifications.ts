import type { JobNotification, Location } from './types'

export type NotificationGroup = {
  label: string
  items: JobNotification[]
}

export function daysAgo(firstSeenAt: string, now: Date): number {
  const then = new Date(firstSeenAt)
  const thenMidnight = new Date(then.getFullYear(), then.getMonth(), then.getDate())
  const nowMidnight = new Date(now.getFullYear(), now.getMonth(), now.getDate())
  return Math.round((nowMidnight.getTime() - thenMidnight.getTime()) / 86_400_000)
}

export function postedLabel(firstSeenAt: string, now: Date): string {
  const days = daysAgo(firstSeenAt, now)
  if (days <= 0) {
    return 'Today'
  }
  if (days === 1) {
    return 'Yesterday'
  }
  return `${days}d ago`
}

export function groupNotifications(
  list: readonly JobNotification[],
  now: Date,
): NotificationGroup[] {
  const groups: NotificationGroup[] = [
    { label: 'Today', items: [] },
    { label: 'Yesterday', items: [] },
    { label: 'This week', items: [] },
    { label: 'Earlier', items: [] },
  ]
  for (const notification of list) {
    const days = daysAgo(notification.firstSeenAt, now)
    const index = days <= 0 ? 0 : days === 1 ? 1 : days < 7 ? 2 : 3
    groups[index].items.push(notification)
  }
  return groups
    .filter((group) => group.items.length > 0)
    .map((group) => ({ label: group.label, items: sortNotifications(group.items) }))
}

export function companyInitials(name: string): string {
  const words = name
    .replace(/\b(Oy|Oyj|Ltd|Ab|Inc)\b\.?/gi, '')
    .split(/[\s.-]+/)
    .filter(Boolean)
  if (words.length === 0) {
    return '?'
  }
  const first = words[0]
  const second = words[1]?.[0] ?? first[1] ?? ''
  return `${first[0]}${second}`.toUpperCase()
}

export function companyTone(name: string): number {
  let hash = 0
  for (let index = 0; index < name.length; index += 1) {
    hash = (hash * 31 + name.charCodeAt(index)) >>> 0
  }
  return (hash % 5) + 1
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
