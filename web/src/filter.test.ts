import { describe, expect, test } from 'bun:test'
import { filterLocations, gradeCounts, narrowJobs, skillCounts } from './filter'
import { STATUS_ORDER } from './geo'
import type { Grade, HiringStatus, Job, Location } from './types'

const ALL_STATUSES = new Set<HiringStatus>(STATUS_ORDER)
const NO_SKILLS: ReadonlySet<string> = new Set()
const NO_GRADES: ReadonlySet<Grade> = new Set()

function job(overrides: Partial<Job>): Job {
  return {
    id: 1,
    title: 'Job',
    url: 'https://example.com/jobs/1',
    isNew: false,
    openApplication: false,
    remote: '',
    skills: [],
    otherPlaces: [],
    requirements: null,
    ...overrides,
  }
}

function location(overrides: Partial<Location> & Pick<Location, 'id'>): Location {
  return {
    companyId: 1,
    companyName: 'Alpha Oy',
    kind: 'head_office',
    street: 'Street 1',
    postalCode: '00100',
    city: 'Helsinki',
    lat: 60.17,
    lon: 24.94,
    approximate: false,
    careersUrl: null,
    careersIsWebsite: false,
    hasFeed: false,
    status: 'hiring',
    jobs: [],
    ...overrides,
  }
}

describe('filterLocations', () => {
  test('keeps every location for all statuses and an empty query', () => {
    const locations = [
      location({ id: 1, status: 'hiring' }),
      location({ id: 2, status: 'open_application_only' }),
      location({ id: 3, status: 'no_openings' }),
      location({ id: 4, status: 'unknown' }),
    ]

    expect(filterLocations(locations, ALL_STATUSES, '', NO_SKILLS)).toEqual(locations)
  })

  test('keeps every location for a whitespace-only query', () => {
    const locations = [location({ id: 1 }), location({ id: 2, status: 'unknown' })]

    expect(filterLocations(locations, ALL_STATUSES, '   \t  ', NO_SKILLS)).toEqual(locations)
  })

  test('keeps only the checked statuses', () => {
    const locations = [
      location({ id: 1, status: 'hiring' }),
      location({ id: 2, status: 'open_application_only' }),
      location({ id: 3, status: 'no_openings' }),
      location({ id: 4, status: 'unknown' }),
    ]

    const filtered = filterLocations(
      locations,
      new Set<HiringStatus>(['no_openings', 'unknown']),
      '',
      NO_SKILLS,
    )

    expect(filtered.map((entry) => entry.id)).toEqual([3, 4])
  })

  test('keeps no location for an empty status set', () => {
    const locations = [location({ id: 1 }), location({ id: 2, status: 'unknown' })]

    expect(filterLocations(locations, new Set<HiringStatus>(), '', NO_SKILLS)).toEqual([])
  })

  test('matches the company name case-insensitively', () => {
    const locations = [location({ id: 1, companyName: 'Alpha Oy' })]

    expect(filterLocations(locations, ALL_STATUSES, 'alpha', NO_SKILLS)).toHaveLength(1)
  })

  test.each([
    {
      field: 'street',
      location: location({ id: 1, street: 'Mannerheimintie 12' }),
      query: 'mannerheimintie',
    },
    { field: 'postal code', location: location({ id: 1, postalCode: '00200' }), query: '00200' },
    { field: 'city', location: location({ id: 1, city: 'Espoo' }), query: 'espoo' },
    {
      field: 'Careers page URL',
      location: location({ id: 1, careersUrl: 'https://careers.example.com/teamtailor' }),
      query: 'teamtailor',
    },
    {
      field: 'Job title',
      location: location({ id: 1, jobs: [job({ title: 'Senior Developer' })] }),
      query: 'developer',
    },
  ])('matches on $field', ({ location: entry, query }) => {
    expect(filterLocations([entry], ALL_STATUSES, query, NO_SKILLS)).toEqual([entry])
  })

  test('requires every term to match, across fields', () => {
    const helsinkiDeveloper = location({
      id: 1,
      city: 'Helsinki',
      jobs: [job({ title: 'Developer' })],
    })
    const tampereDeveloper = location({
      id: 2,
      city: 'Tampere',
      jobs: [job({ title: 'Developer' })],
    })
    const helsinkiOther = location({
      id: 3,
      city: 'Helsinki',
      jobs: [job({ title: 'Designer' })],
    })

    const filtered = filterLocations(
      [helsinkiDeveloper, tampereDeveloper, helsinkiOther],
      ALL_STATUSES,
      'helsinki developer',
      NO_SKILLS,
    )

    expect(filtered.map((entry) => entry.id)).toEqual([1])
  })

  test('drops a location with no Careers page for a non-matching query', () => {
    const locations = [location({ id: 1, careersUrl: null, companyName: 'Alpha Oy' })]

    expect(filterLocations(locations, ALL_STATUSES, 'beta', NO_SKILLS)).toEqual([])
  })

  test('never matches a term across a field boundary', () => {
    const locations = [location({ id: 1, companyName: 'Alpha Oy', city: 'Helsinki' })]

    expect(filterLocations(locations, ALL_STATUSES, 'oyhelsinki', NO_SKILLS)).toEqual([])
  })

  test('keeps a location with a job matching any picked skill', () => {
    const java = location({ id: 1, jobs: [job({ id: 1, skills: ['Java'] })] })
    const react = location({ id: 2, jobs: [job({ id: 2, skills: ['React'] })] })
    const go = location({ id: 3, jobs: [job({ id: 3, skills: ['Go'] })] })

    const filtered = filterLocations(
      [java, react, go],
      ALL_STATUSES,
      '',
      new Set(['Java', 'React']),
    )

    expect(filtered.map((entry) => entry.id)).toEqual([1, 2])
  })

  test('hides a location whose jobs have no picked skill', () => {
    const withJava = location({ id: 1, jobs: [job({ id: 1, skills: ['Java'] })] })
    const without = location({ id: 2, jobs: [job({ id: 2, skills: ['Python'] })] })

    const filtered = filterLocations([withJava, without], ALL_STATUSES, '', new Set(['Java']))

    expect(filtered.map((entry) => entry.id)).toEqual([1])
  })

  test('never matches an open application', () => {
    const entry = location({
      id: 1,
      status: 'open_application_only',
      jobs: [job({ id: 1, openApplication: true, skills: [] })],
    })

    expect(filterLocations([entry], ALL_STATUSES, '', new Set(['Java']))).toEqual([])
  })

  test('applies the query to the narrowed jobs', () => {
    const entry = location({
      id: 1,
      jobs: [
        job({ id: 1, title: 'Java Developer', skills: ['Java'] }),
        job({ id: 2, title: 'React Developer', skills: ['React'] }),
      ],
    })

    const filtered = filterLocations([entry], ALL_STATUSES, 'java', new Set(['Java']))

    expect(filtered).toHaveLength(1)
    expect(filtered[0].jobs.map((item) => item.id)).toEqual([1])
    expect(filterLocations([entry], ALL_STATUSES, 'react', new Set(['Java']))).toEqual([])
  })

  test('does not match the query against skills', () => {
    const entry = location({
      id: 1,
      jobs: [job({ id: 1, title: 'Developer', skills: ['Java'] })],
    })

    expect(filterLocations([entry], ALL_STATUSES, 'java', new Set(['Java']))).toEqual([])
  })

  test('returns locations unchanged for an empty skill set', () => {
    const first = location({ id: 1, jobs: [job({ id: 1, skills: ['Java'] })] })
    const second = location({ id: 2, status: 'unknown' })

    const filtered = filterLocations([first, second], ALL_STATUSES, '', NO_SKILLS)

    expect(filtered).toEqual([first, second])
    expect(filtered[0]).toBe(first)
    expect(filtered[1]).toBe(second)
  })
})

describe('narrowJobs', () => {
  test('returns the same location when no skills are picked', () => {
    const entry = location({ id: 1, jobs: [job({ id: 1, skills: ['Java'] })] })

    expect(narrowJobs(entry, NO_SKILLS)).toBe(entry)
  })

  test('returns the same location when no grades are ticked', () => {
    const entry = location({ id: 1, jobs: [job({ id: 1, grade: 'A' })] })

    expect(narrowJobs(entry, NO_SKILLS, NO_GRADES)).toBe(entry)
    expect(filterLocations([entry], ALL_STATUSES, '', NO_SKILLS, NO_GRADES)[0]).toBe(entry)
  })

  test('keeps only jobs with a ticked grade', () => {
    const entry = location({
      id: 1,
      jobs: [job({ id: 1, grade: 'A' }), job({ id: 2, grade: 'B' }), job({ id: 3, grade: null })],
    })

    const narrowed = narrowJobs(entry, NO_SKILLS, new Set<Grade>(['A']))

    expect(narrowed.jobs.map((item) => item.id)).toEqual([1])
  })

  test('hides not-graded jobs while a grade is ticked', () => {
    const entry = location({
      id: 1,
      jobs: [job({ id: 1, grade: null }), job({ id: 2, grade: undefined })],
    })

    expect(narrowJobs(entry, NO_SKILLS, new Set<Grade>(['A'])).jobs).toEqual([])
    expect(filterLocations([entry], ALL_STATUSES, '', NO_SKILLS, new Set<Grade>(['A']))).toEqual([])
  })

  test('hides a location when skill and grade match different jobs', () => {
    const entry = location({
      id: 1,
      jobs: [
        job({ id: 1, skills: ['Java'], grade: 'B' }),
        job({ id: 2, skills: ['React'], grade: 'A' }),
      ],
    })

    const filtered = filterLocations(
      [entry],
      ALL_STATUSES,
      '',
      new Set(['Java']),
      new Set<Grade>(['A']),
    )

    expect(filtered).toEqual([])
  })

  test('keeps jobs that satisfy both filters', () => {
    const entry = location({
      id: 1,
      jobs: [
        job({ id: 1, skills: ['Java'], grade: 'A' }),
        job({ id: 2, skills: ['Java'], grade: 'B' }),
        job({ id: 3, skills: ['React'], grade: 'A' }),
      ],
    })

    const filtered = filterLocations(
      [entry],
      ALL_STATUSES,
      '',
      new Set(['Java']),
      new Set<Grade>(['A']),
    )

    expect(filtered).toHaveLength(1)
    expect(filtered[0].jobs.map((item) => item.id)).toEqual([1])
  })
})

describe('skillCounts', () => {
  test('counts a job at two locations once and sorts by count then name', () => {
    const shared = job({ id: 7, skills: ['React', 'Java'] })
    const locations = [
      location({ id: 1, jobs: [shared, job({ id: 8, skills: ['React', 'Go'] })] }),
      location({ id: 2, jobs: [shared, job({ id: 9, skills: ['Go'] })] }),
    ]

    expect(skillCounts(locations)).toEqual([
      { skill: 'Go', count: 2 },
      { skill: 'React', count: 2 },
      { skill: 'Java', count: 1 },
    ])
  })
})

describe('gradeCounts', () => {
  test('counts a job at two locations once and skips jobs without a grade', () => {
    const shared = job({ id: 7, grade: 'A' })
    const locations = [
      location({ id: 1, jobs: [shared, job({ id: 8, grade: 'C' }), job({ id: 9, grade: null })] }),
      location({ id: 2, jobs: [shared, job({ id: 10, grade: 'A' }), job({ id: 11 })] }),
    ]

    expect(gradeCounts(locations)).toEqual({ A: 2, B: 0, C: 1, D: 0 })
  })
})
