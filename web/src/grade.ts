import type { Grade, Job, JobRequirements, Profile } from './types'

export const FIELDS: { id: string; label: string; related: string[] }[] = [
  {
    id: 'software',
    label: 'Software development',
    related: [
      'data',
      'infrastructure',
      'security',
      'testing',
      'embedded',
      'design',
      'product',
      'consulting',
      'support',
    ],
  },
  { id: 'data', label: 'Data and AI', related: ['software', 'infrastructure', 'consulting'] },
  {
    id: 'infrastructure',
    label: 'Cloud and IT operations',
    related: ['software', 'data', 'security', 'support', 'consulting'],
  },
  { id: 'security', label: 'Cyber security', related: ['software', 'infrastructure'] },
  { id: 'testing', label: 'Testing and QA', related: ['software', 'embedded'] },
  { id: 'embedded', label: 'Embedded and hardware', related: ['software', 'testing'] },
  { id: 'design', label: 'UX and UI design', related: ['software', 'product', 'marketing'] },
  {
    id: 'product',
    label: 'Product and project management',
    related: ['software', 'design', 'consulting'],
  },
  {
    id: 'consulting',
    label: 'Business systems and IT consulting',
    related: ['software', 'data', 'infrastructure', 'product', 'support'],
  },
  {
    id: 'support',
    label: 'Customer and technical support',
    related: ['software', 'infrastructure', 'consulting', 'sales'],
  },
  { id: 'sales', label: 'Sales and account management', related: ['support', 'marketing'] },
  { id: 'marketing', label: 'Marketing and communications', related: ['design', 'sales'] },
  { id: 'people', label: 'HR and recruiting', related: [] },
  { id: 'finance', label: 'Finance, legal and administration', related: [] },
]

export const LEVELS: { id: string; label: string }[] = [
  { id: 'junior', label: 'Junior' },
  { id: 'mid', label: 'Mid-level' },
  { id: 'senior', label: 'Senior' },
  { id: 'lead', label: 'Lead' },
]

export const GRADES: { grade: Grade; label: string; description: string }[] = [
  { grade: 'A', label: 'Strong match', description: 'Made for your skill set' },
  { grade: 'B', label: 'Good fit', description: 'A little room to grow' },
  { grade: 'C', label: 'Long shot', description: 'Explore something new' },
  { grade: 'D', label: 'No connection', description: 'Outside your Profile' },
]

const GRADE_RANK: Record<Grade, number> = { A: 0, B: 1, C: 2, D: 3 }

function levelIndex(id: string): number {
  return LEVELS.findIndex((level) => level.id === id)
}

function worseGrade(a: Grade, b: Grade): Grade {
  return GRADE_RANK[a] >= GRADE_RANK[b] ? a : b
}

function skillGrade(profile: Profile, requirements: JobRequirements): Grade {
  const groups = requirements.mustHave ?? []
  if (groups.length === 0) {
    return 'B'
  }
  const skills = new Set(profile.skills)
  const met = groups.filter((group) => group.some((skill) => skills.has(skill))).length
  if (met * 5 >= groups.length * 4) {
    return 'A'
  }
  if (met * 2 >= groups.length) {
    return 'B'
  }
  return 'C'
}

function levelLimit(profile: Profile, requirements: JobRequirements): Grade {
  const profileLevel = levelIndex(profile.level)
  const jobLevel = levelIndex(requirements.level)
  if (profileLevel < 0 || jobLevel < 0) {
    return 'A'
  }
  if (jobLevel > profileLevel + 1) {
    return 'C'
  }
  if (jobLevel !== profileLevel) {
    return 'B'
  }
  return 'A'
}

export function gradeJob(
  profile: Profile,
  requirements: JobRequirements | null | undefined,
): Grade | null {
  if (!requirements) {
    return null
  }
  if (requirements.field === 'unclear') {
    return null
  }
  if (requirements.field !== profile.field) {
    const field = FIELDS.find((entry) => entry.id === profile.field)
    if (!field || requirements.field === 'other' || !field.related.includes(requirements.field)) {
      return 'D'
    }
    return 'C'
  }
  return worseGrade(skillGrade(profile, requirements), levelLimit(profile, requirements))
}

export function withGrades<T extends { jobs: Job[] }>(items: T[], profile: Profile | null): T[] {
  if (!profile) {
    return items
  }
  return items.map((item) => ({
    ...item,
    jobs: item.jobs.map((job) => ({
      ...job,
      grade: gradeJob(profile, job.requirements),
    })),
  }))
}
