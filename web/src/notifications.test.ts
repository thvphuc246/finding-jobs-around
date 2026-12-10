import { describe, expect, test } from 'bun:test'
import {
  markSeen,
  notificationText,
  postedLabel,
  sortNotifications,
  unseenJobIdsAt,
} from './notifications'
import type { Job, JobNotification, Location } from './types'

function at(year: number, month: number, day: number, hour = 12) {
  return new Date(year, month, day, hour)
}

function notification(overrides: Partial<JobNotification> = {}): JobNotification {
  return {
    jobId: 1,
    title: 'Developer',
    companyName: 'Alpha Oy',
    source: 'members',
    locationId: 10,
    firstSeenAt: at(2026, 11, 10, 9).toISOString(),
    seen: false,
    ...overrides,
  }
}

function job(overrides: Partial<Job> = {}): Job {
  return {
    id: 1,
    title: 'Developer',
    url: 'https://alpha.example/jobs/1',
    isNew: true,
    openApplication: false,
    remote: '',
    otherPlaces: [],
    ...overrides,
  }
}

function location(jobs: Job[]): Location {
  return {
    id: 10,
    companyId: 1,
    companyName: 'Alpha Oy',
    kind: 'head_office',
    street: 'Alpha Street 1',
    postalCode: '00100',
    city: 'Helsinki',
    lat: 60.17,
    lon: 24.94,
    approximate: false,
    careersUrl: null,
    careersIsWebsite: false,
    hasFeed: false,
    status: 'hiring',
    jobs,
  }
}

describe('postedLabel', () => {
  test('same day is today', () => {
    expect(postedLabel(at(2026, 11, 10, 9).toISOString(), at(2026, 11, 10, 18))).toBe('today')
  })

  test('late evening yesterday is yesterday in the morning', () => {
    expect(postedLabel(at(2026, 11, 10, 23).toISOString(), at(2026, 11, 11, 1))).toBe('yesterday')
  })

  test('three calendar days back', () => {
    expect(postedLabel(at(2026, 11, 8, 12).toISOString(), at(2026, 11, 11, 12))).toBe('3 days ago')
  })
})

describe('notificationText', () => {
  test('an unseen job has the prefix', () => {
    expect(notificationText(notification(), at(2026, 11, 11, 12))).toEqual({
      prefix: 'New job: ',
      text: 'Developer at Alpha Oy is posted yesterday',
    })
  })

  test('a seen job has no prefix', () => {
    expect(notificationText(notification({ seen: true }), at(2026, 11, 11, 12))).toEqual({
      prefix: null,
      text: 'Developer at Alpha Oy is posted yesterday',
    })
  })
})

describe('sortNotifications', () => {
  test('unseen first, then newest first', () => {
    const list = [
      notification({ jobId: 1, firstSeenAt: at(2026, 11, 9).toISOString() }),
      notification({ jobId: 2, firstSeenAt: at(2026, 11, 11).toISOString() }),
      notification({ jobId: 3, firstSeenAt: at(2026, 11, 11).toISOString(), seen: true }),
      notification({ jobId: 4, firstSeenAt: at(2026, 11, 10).toISOString(), seen: true }),
    ]

    expect(sortNotifications(list).map((entry) => entry.jobId)).toEqual([2, 1, 3, 4])
  })
})

describe('markSeen', () => {
  test('sets seen on the matching entries only', () => {
    const list = [notification({ jobId: 1 }), notification({ jobId: 2 })]

    expect(markSeen(list, new Set([2])).map((entry) => entry.seen)).toEqual([false, true])
  })
})

describe('unseenJobIdsAt', () => {
  const place = location([
    job({ id: 1 }),
    job({ id: 2, openApplication: true }),
    job({ id: 3, isNew: false }),
  ])

  test('keeps only new jobs that are not open applications', () => {
    const list = [
      notification({ jobId: 1 }),
      notification({ jobId: 2 }),
      notification({ jobId: 3 }),
    ]

    expect(unseenJobIdsAt(place, list)).toEqual([1])
  })

  test('skips jobs already seen', () => {
    expect(unseenJobIdsAt(place, [notification({ jobId: 1, seen: true })])).toEqual([])
  })
})
