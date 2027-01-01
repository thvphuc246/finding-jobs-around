import { describe, expect, test } from 'bun:test'
import {
  companyInitials,
  companyTone,
  groupNotifications,
  markSeen,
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
    url: 'https://alpha.example/jobs/1',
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
    skills: [],
    otherPlaces: [],
    requirements: null,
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
  test('same day is Today', () => {
    expect(postedLabel(at(2026, 11, 10, 9).toISOString(), at(2026, 11, 10, 18))).toBe('Today')
  })

  test('late evening yesterday is Yesterday in the morning', () => {
    expect(postedLabel(at(2026, 11, 10, 23).toISOString(), at(2026, 11, 11, 1))).toBe('Yesterday')
  })

  test('three calendar days back', () => {
    expect(postedLabel(at(2026, 11, 8, 12).toISOString(), at(2026, 11, 11, 12))).toBe('3d ago')
  })
})

describe('groupNotifications', () => {
  const now = at(2026, 11, 11, 12)

  test('labels come out in order Today, Yesterday, This week, Earlier', () => {
    const list = [
      notification({ jobId: 1, firstSeenAt: at(2026, 11, 4, 9).toISOString() }),
      notification({ jobId: 2, firstSeenAt: at(2026, 11, 11, 9).toISOString() }),
      notification({ jobId: 3, firstSeenAt: at(2026, 11, 5, 9).toISOString() }),
      notification({ jobId: 4, firstSeenAt: at(2026, 11, 10, 9).toISOString() }),
    ]

    expect(groupNotifications(list, now).map((group) => group.label)).toEqual([
      'Today',
      'Yesterday',
      'This week',
      'Earlier',
    ])
  })

  test('6 days is This week and 7 days is Earlier', () => {
    expect(
      groupNotifications(
        [notification({ jobId: 1, firstSeenAt: at(2026, 11, 5, 9).toISOString() })],
        now,
      ).map((group) => group.label),
    ).toEqual(['This week'])

    expect(
      groupNotifications(
        [notification({ jobId: 1, firstSeenAt: at(2026, 11, 4, 9).toISOString() })],
        now,
      ).map((group) => group.label),
    ).toEqual(['Earlier'])
  })

  test('unseen comes before seen inside a group', () => {
    const list = [
      notification({
        jobId: 1,
        firstSeenAt: at(2026, 11, 10, 15).toISOString(),
        seen: true,
      }),
      notification({
        jobId: 2,
        firstSeenAt: at(2026, 11, 10, 9).toISOString(),
        seen: false,
      }),
    ]

    const [group] = groupNotifications(list, now)

    expect(group.items.map((entry) => entry.jobId)).toEqual([2, 1])
  })

  test('empty groups are absent', () => {
    const list = [notification({ jobId: 1, firstSeenAt: at(2026, 11, 11, 9).toISOString() })]

    expect(groupNotifications(list, now).map((group) => group.label)).toEqual(['Today'])
  })
})

describe('companyInitials', () => {
  test('uses the first letters of two words', () => {
    expect(companyInitials('Alpha Oy')).toBe('AL')
    expect(companyInitials('Talented Growth Oy')).toBe('TG')
  })

  test('falls back to the second letter for one word', () => {
    expect(companyInitials('AutoVex.fi')).toBe('AF')
  })

  test('returns a question mark when no word remains', () => {
    expect(companyInitials('Oy')).toBe('?')
  })
})

describe('companyTone', () => {
  test('is always between 1 and 5', () => {
    for (const name of ['Alpha Oy', 'AutoVex.fi', 'Enfo Oy', 'Witted Megacorp Oyj', '']) {
      const tone = companyTone(name)
      expect(tone).toBeGreaterThanOrEqual(1)
      expect(tone).toBeLessThanOrEqual(5)
    }
  })

  test('gives the same name the same tone', () => {
    expect(companyTone('Alpha Oy')).toBe(companyTone('Alpha Oy'))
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
    job({ id: 1, url: 'https://alpha.example/jobs/1' }),
    job({ id: 2, url: 'https://alpha.example/jobs/2', openApplication: true }),
    job({ id: 3, url: 'https://alpha.example/jobs/3', isNew: false }),
  ])

  test('keeps only new jobs that are not open applications', () => {
    const list = [
      notification({ jobId: 1, url: 'https://alpha.example/jobs/1' }),
      notification({ jobId: 2, url: 'https://alpha.example/jobs/2' }),
      notification({ jobId: 3, url: 'https://alpha.example/jobs/3' }),
    ]

    expect(unseenJobIdsAt(place, list)).toEqual([1])
  })

  test('skips jobs already seen', () => {
    expect(
      unseenJobIdsAt(place, [
        notification({ jobId: 1, url: 'https://alpha.example/jobs/1', seen: true }),
      ]),
    ).toEqual([])
  })

  test("returns the notification's job id for a job with the same URL", () => {
    const shared = location([job({ id: 99, url: 'https://alpha.example/jobs/shared' })])

    expect(
      unseenJobIdsAt(shared, [
        notification({ jobId: 7, url: 'https://alpha.example/jobs/shared' }),
      ]),
    ).toEqual([7])
  })
})
