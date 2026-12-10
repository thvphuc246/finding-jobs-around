import type { HiringStatus, Location } from './types'

export type StatusStyle = {
  label: string
  color: string
  stroke?: string
}

export const STATUS: Record<HiringStatus, StatusStyle> = {
  hiring: { label: 'Hiring', color: '#137d41' },
  open_application_only: { label: 'Open application only', color: '#934f00' },
  no_openings: { label: 'No openings', color: '#62748e' },
  unknown: { label: 'Unknown', color: '#ffffff', stroke: '#62748e' },
}

export const STATUS_ORDER: HiringStatus[] = [
  'hiring',
  'open_application_only',
  'no_openings',
  'unknown',
]

export type PointProperties = {
  id: number
  status: HiringStatus
  jobCount: number
}

export type PointFeature = {
  type: 'Feature'
  geometry: { type: 'Point'; coordinates: [number, number] }
  properties: PointProperties
}

export type PointCollection = {
  type: 'FeatureCollection'
  features: PointFeature[]
}

export function toFeatureCollection(locations: Location[]): PointCollection {
  return {
    type: 'FeatureCollection',
    features: locations.map((location) => ({
      type: 'Feature',
      geometry: { type: 'Point', coordinates: [location.lon, location.lat] },
      properties: {
        id: location.id,
        status: location.status,
        jobCount: location.jobs.filter((job) => !job.openApplication).length,
      },
    })),
  }
}

const STACK_RADIUS_METRES = 25
const PIN_SPACING_METRES = 17
const GOLDEN_ANGLE = Math.PI * (3 - Math.sqrt(5))
const METRES_PER_DEGREE = 111_320

function metresBetween(a: { lat: number; lon: number }, b: { lat: number; lon: number }): number {
  const dy = (b.lat - a.lat) * METRES_PER_DEGREE
  const dx = (b.lon - a.lon) * METRES_PER_DEGREE * Math.cos((a.lat * Math.PI) / 180)
  return Math.sqrt(dx * dx + dy * dy)
}

export function spreadOverlaps(locations: Location[]): Location[] {
  const ordered = [...locations].sort((a, b) => a.id - b.id)
  const stacks: { anchor: Location; members: Location[] }[] = []

  for (const location of ordered) {
    const stack = stacks.find(
      (candidate) => metresBetween(candidate.anchor, location) <= STACK_RADIUS_METRES,
    )
    if (stack) {
      stack.members.push(location)
    } else {
      stacks.push({ anchor: location, members: [location] })
    }
  }

  const spread = new Map<number, Location>()
  for (const stack of stacks) {
    if (stack.members.length === 1) {
      const [member] = stack.members
      spread.set(member.id, member)
      continue
    }

    const anchor = stack.anchor
    const cosLat = Math.cos((anchor.lat * Math.PI) / 180)
    stack.members.forEach((member, index) => {
      const radius = PIN_SPACING_METRES * Math.sqrt(index + 0.5)
      const angle = index * GOLDEN_ANGLE
      spread.set(member.id, {
        ...member,
        lat: anchor.lat + (radius * Math.sin(angle)) / METRES_PER_DEGREE,
        lon: anchor.lon + (radius * Math.cos(angle)) / (METRES_PER_DEGREE * cosLat),
      })
    })
  }

  return locations.map((location) => spread.get(location.id) ?? location)
}

export function boundsOf(locations: Location[]): [[number, number], [number, number]] {
  if (locations.length === 0) {
    return [
      [-180, -85],
      [180, 85],
    ]
  }

  let west = Number.POSITIVE_INFINITY
  let south = Number.POSITIVE_INFINITY
  let east = Number.NEGATIVE_INFINITY
  let north = Number.NEGATIVE_INFINITY

  for (const location of locations) {
    west = Math.min(west, location.lon)
    south = Math.min(south, location.lat)
    east = Math.max(east, location.lon)
    north = Math.max(north, location.lat)
  }

  return [
    [west, south],
    [east, north],
  ]
}
