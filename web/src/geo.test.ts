import { describe, expect, test } from 'bun:test'
import { boundsOf, spreadOverlaps, toFeatureCollection } from './geo'
import type { Job, Location } from './types'

const METRES_PER_DEGREE = 111_320

function metresBetween(a: { lat: number; lon: number }, b: { lat: number; lon: number }): number {
  const dy = (b.lat - a.lat) * METRES_PER_DEGREE
  const dx = (b.lon - a.lon) * METRES_PER_DEGREE * Math.cos((a.lat * Math.PI) / 180)
  return Math.sqrt(dx * dx + dy * dy)
}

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

describe('toFeatureCollection', () => {
  test('uses longitude then latitude as coordinates', () => {
    const collection = toFeatureCollection([location({ id: 1, lon: 24.94, lat: 60.17 })])

    expect(collection.features[0].geometry.coordinates).toEqual([24.94, 60.17])
  })

  test('counts real jobs and excludes open applications', () => {
    const collection = toFeatureCollection([
      location({
        id: 1,
        jobs: [job({ id: 1 }), job({ id: 2 }), job({ id: 3, openApplication: true })],
      }),
    ])

    expect(collection.features[0].properties.jobCount).toBe(2)
  })
})

describe('spreadOverlaps', () => {
  test('keeps a lone location as the same object', () => {
    const lone = location({ id: 1 })

    expect(spreadOverlaps([lone])[0]).toBe(lone)
  })

  test('separates two locations at identical coordinates', () => {
    const origin = location({ id: 1 })
    const [first, second] = spreadOverlaps([origin, location({ id: 2 })])

    expect([first.lat, first.lon]).not.toEqual([second.lat, second.lon])
    expect(metresBetween(first, second)).toBeGreaterThanOrEqual(20)
    expect(metresBetween(first, origin)).toBeLessThanOrEqual(40)
    expect(metresBetween(second, origin)).toBeLessThanOrEqual(40)
  })

  test('spreads twenty locations at one point without stacking', () => {
    const origin = location({ id: 1 })
    const spread = spreadOverlaps(
      Array.from({ length: 20 }, (_, index) => location({ id: index + 1 })),
    )

    for (let i = 0; i < spread.length; i += 1) {
      expect(metresBetween(spread[i], origin)).toBeLessThanOrEqual(100)
      for (let j = i + 1; j < spread.length; j += 1) {
        expect(metresBetween(spread[i], spread[j])).toBeGreaterThanOrEqual(15)
      }
    }
  })

  test('spreads two locations five metres apart as one stack', () => {
    const [first, second] = spreadOverlaps([
      location({ id: 1 }),
      location({ id: 2, lat: 60.17 + 5 / METRES_PER_DEGREE }),
    ])

    expect(metresBetween(first, second)).toBeGreaterThanOrEqual(20)
  })

  test('leaves two locations five hundred metres apart unchanged', () => {
    const first = location({ id: 1 })
    const second = location({ id: 2, lat: 60.17 + 500 / METRES_PER_DEGREE })

    const [placedFirst, placedSecond] = spreadOverlaps([first, second])

    expect(placedFirst).toBe(first)
    expect(placedSecond).toBe(second)
  })

  test('gives each id the same coordinates whatever the input order', () => {
    const list = [
      location({ id: 3 }),
      location({ id: 1 }),
      location({ id: 2, lat: 60.171 }),
      location({ id: 4, lon: 24.941 }),
    ]

    const forward = spreadOverlaps(list)
    const backward = spreadOverlaps([...list].reverse())
    const forwardById = new Map(forward.map((item) => [item.id, item]))
    const backwardById = new Map(backward.map((item) => [item.id, item]))

    expect(backward.map((item) => item.id)).toEqual(list.map((item) => item.id).reverse())
    for (const item of list) {
      const a = forwardById.get(item.id)
      const b = backwardById.get(item.id)
      expect(a).toBeDefined()
      expect(b).toBeDefined()
      expect([b?.lat, b?.lon]).toEqual([a?.lat, a?.lon])
    }
  })

  test('changes only latitude and longitude', () => {
    const first = location({ id: 1, companyName: 'Alpha Oy', status: 'no_openings' })
    const second = location({ id: 2, companyName: 'Beta Oy', street: 'Street 2' })

    const [placedFirst, placedSecond] = spreadOverlaps([first, second])

    expect(placedFirst.companyName).toBe('Alpha Oy')
    expect(placedFirst.status).toBe('no_openings')
    expect(placedSecond.companyName).toBe('Beta Oy')
    expect(placedSecond.street).toBe('Street 2')
  })
})

describe('boundsOf', () => {
  test('wraps a single location', () => {
    expect(boundsOf([location({ id: 1, lon: 24.94, lat: 60.17 })])).toEqual([
      [24.94, 60.17],
      [24.94, 60.17],
    ])
  })

  test('covers every location', () => {
    expect(
      boundsOf([
        location({ id: 1, lon: 24.94, lat: 60.17 }),
        location({ id: 2, lon: 23.76, lat: 61.5 }),
        location({ id: 3, lon: 25.04, lat: 60.29 }),
      ]),
    ).toEqual([
      [23.76, 60.17],
      [25.04, 61.5],
    ])
  })
})
