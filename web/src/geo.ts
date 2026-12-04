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
