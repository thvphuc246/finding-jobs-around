import type { Location } from './types'

export function replaceCompany(
  locations: Location[],
  companyId: number,
  updated: Location[],
): Location[] {
  return [...locations.filter((location) => location.companyId !== companyId), ...updated]
}
