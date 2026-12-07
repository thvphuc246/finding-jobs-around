import { describe, expect, test } from 'bun:test'
import { filterLocations } from './filter'
import { STATUS_ORDER } from './geo'
import type { HiringStatus, Job, Location } from './types'

const ALL_STATUSES = new Set<HiringStatus>(STATUS_ORDER)

function job(overrides: Partial<Job>): Job {
  return {
    id: 1,
    title: 'Job',
    url: 'https://example.com/jobs/1',
    isNew: false,
    openApplication: false,
    remote: '',
    otherPlaces: [],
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

    expect(filterLocations(locations, ALL_STATUSES, '')).toEqual(locations)
  })

  test('keeps every location for a whitespace-only query', () => {
    const locations = [location({ id: 1 }), location({ id: 2, status: 'unknown' })]

    expect(filterLocations(locations, ALL_STATUSES, '   \t  ')).toEqual(locations)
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
    )

    expect(filtered.map((entry) => entry.id)).toEqual([3, 4])
  })

  test('keeps no location for an empty status set', () => {
    const locations = [location({ id: 1 }), location({ id: 2, status: 'unknown' })]

    expect(filterLocations(locations, new Set<HiringStatus>(), '')).toEqual([])
  })

  test('matches the company name case-insensitively', () => {
    const locations = [location({ id: 1, companyName: 'Alpha Oy' })]

    expect(filterLocations(locations, ALL_STATUSES, 'alpha')).toHaveLength(1)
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
    expect(filterLocations([entry], ALL_STATUSES, query)).toEqual([entry])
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
    )

    expect(filtered.map((entry) => entry.id)).toEqual([1])
  })

  test('drops a location with no Careers page for a non-matching query', () => {
    const locations = [location({ id: 1, careersUrl: null, companyName: 'Alpha Oy' })]

    expect(filterLocations(locations, ALL_STATUSES, 'beta')).toEqual([])
  })

  test('never matches a term across a field boundary', () => {
    const locations = [location({ id: 1, companyName: 'Alpha Oy', city: 'Helsinki' })]

    expect(filterLocations(locations, ALL_STATUSES, 'oyhelsinki')).toEqual([])
  })
})
