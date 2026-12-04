import type { HiringStatus, Location } from './types'

function searchableText(location: Location): string {
  return [
    location.companyName,
    location.street,
    location.postalCode,
    location.city,
    location.careersUrl ?? '',
    ...location.jobs.map((job) => job.title),
  ]
    .join('\n')
    .toLowerCase()
}

export function filterLocations(
  locations: Location[],
  statuses: ReadonlySet<HiringStatus>,
  query: string,
): Location[] {
  const terms = query.trim().toLowerCase().split(/\s+/).filter(Boolean)

  return locations.filter((location) => {
    if (!statuses.has(location.status)) {
      return false
    }
    const text = searchableText(location)
    return terms.every((term) => text.includes(term))
  })
}
