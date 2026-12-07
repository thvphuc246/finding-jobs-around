import { describe, expect, test } from 'bun:test'
import { replaceCompany } from './locations'
import type { Location } from './types'

function location(id: number, companyId: number, status: Location['status']): Location {
  return {
    id,
    companyId,
    companyName: `Company ${companyId}`,
    kind: 'head_office',
    street: 'Testikatu 1',
    postalCode: '00100',
    city: 'Helsinki',
    lat: 60.17,
    lon: 24.94,
    approximate: false,
    careersUrl: null,
    careersIsWebsite: false,
    hasFeed: false,
    status,
    jobs: [],
  }
}

describe('replaceCompany', () => {
  test('replaces only the target company locations', () => {
    const kept = location(1, 20, 'no_openings')
    const replaced = location(2, 10, 'unknown')
    const updated = location(3, 10, 'hiring')

    expect(replaceCompany([kept, replaced], 10, [updated])).toEqual([kept, updated])
  })

  test('appends all updated locations for the company', () => {
    const kept = location(1, 20, 'no_openings')
    const first = location(2, 10, 'hiring')
    const second = location(3, 10, 'unknown')

    expect(replaceCompany([kept], 10, [first, second])).toEqual([kept, first, second])
  })
})
