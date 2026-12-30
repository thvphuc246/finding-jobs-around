import type { Grade, HiringStatus, Location } from './types'

export type SkillCount = {
  skill: string
  count: number
}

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

export function narrowJobs(
  location: Location,
  skills: ReadonlySet<string>,
  grades: ReadonlySet<Grade> = new Set(),
): Location {
  if (skills.size === 0 && grades.size === 0) {
    return location
  }
  return {
    ...location,
    jobs: location.jobs.filter((job) => {
      if (skills.size > 0 && !job.skills.some((skill) => skills.has(skill))) {
        return false
      }
      if (grades.size > 0 && (job.grade == null || !grades.has(job.grade))) {
        return false
      }
      return true
    }),
  }
}

export function filterLocations(
  locations: Location[],
  statuses: ReadonlySet<HiringStatus>,
  query: string,
  skills: ReadonlySet<string>,
  grades: ReadonlySet<Grade> = new Set(),
): Location[] {
  const terms = query.trim().toLowerCase().split(/\s+/).filter(Boolean)

  return locations
    .map((location) => narrowJobs(location, skills, grades))
    .filter((location) => {
      if (!statuses.has(location.status)) {
        return false
      }
      if ((skills.size > 0 || grades.size > 0) && location.jobs.length === 0) {
        return false
      }
      const text = searchableText(location)
      return terms.every((term) => text.includes(term))
    })
}

export function skillCounts(locations: Location[]): SkillCount[] {
  const jobsBySkill = new Map<string, Set<number>>()
  for (const location of locations) {
    for (const job of location.jobs) {
      for (const skill of job.skills) {
        let ids = jobsBySkill.get(skill)
        if (!ids) {
          ids = new Set()
          jobsBySkill.set(skill, ids)
        }
        ids.add(job.id)
      }
    }
  }
  return [...jobsBySkill.entries()]
    .map(([skill, ids]) => ({ skill, count: ids.size }))
    .sort((a, b) => b.count - a.count || a.skill.localeCompare(b.skill))
}

export function gradeCounts(locations: Location[]): Record<Grade, number> {
  const gradeByJob = new Map<number, Grade>()
  for (const location of locations) {
    for (const job of location.jobs) {
      if (job.grade != null) {
        gradeByJob.set(job.id, job.grade)
      }
    }
  }
  const counts: Record<Grade, number> = { A: 0, B: 0, C: 0, D: 0 }
  for (const grade of gradeByJob.values()) {
    counts[grade] += 1
  }
  return counts
}
