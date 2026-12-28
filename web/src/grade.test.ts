import { describe, expect, test } from 'bun:test'
import { FIELDS, gradeJob, withGrades } from './grade'
import type { Grade, Job, JobRequirements, Profile } from './types'

const profile: Profile = {
  field: 'software',
  level: 'mid',
  skills: ['Java', 'Spring', 'PostgreSQL', 'Docker'],
}

function requirements(overrides: Partial<JobRequirements> = {}): JobRequirements {
  return {
    field: 'software',
    level: 'mid',
    mustHave: [['Java'], ['Spring'], ['PostgreSQL'], ['Docker']],
    ...overrides,
  }
}

describe('gradeJob', () => {
  test.each<[string, Profile, JobRequirements | null | undefined, Grade | null]>([
    ['all 4 must-haves', profile, requirements(), 'A'],
    [
      '4 of 5 must-haves',
      profile,
      requirements({
        mustHave: [['Java'], ['Spring'], ['PostgreSQL'], ['Docker'], ['Kotlin']],
      }),
      'A',
    ],
    [
      '3 of 4 must-haves',
      profile,
      requirements({ mustHave: [['Java'], ['Spring'], ['PostgreSQL'], ['Kotlin']] }),
      'B',
    ],
    [
      '2 of 4 must-haves',
      profile,
      requirements({ mustHave: [['Java'], ['Spring'], ['Kotlin'], ['TypeScript']] }),
      'B',
    ],
    [
      '1 of 4 must-haves',
      profile,
      requirements({ mustHave: [['Java'], ['Kotlin'], ['TypeScript'], ['Python']] }),
      'C',
    ],
    [
      'alternatives in one must-have',
      profile,
      requirements({ mustHave: [['Kotlin', 'Java']] }),
      'A',
    ],
    ['no must-haves', profile, requirements({ mustHave: [] }), 'B'],
    ['unspecified job level', profile, requirements({ level: 'unspecified' }), 'A'],
    ['senior job', profile, requirements({ level: 'senior' }), 'B'],
    ['lead job', profile, requirements({ level: 'lead' }), 'C'],
    ['junior job', profile, requirements({ level: 'junior' }), 'B'],
    [
      'senior job with 1 of 4 must-haves',
      profile,
      requirements({
        level: 'senior',
        mustHave: [['Java'], ['Kotlin'], ['TypeScript'], ['Python']],
      }),
      'C',
    ],
    ['related data field', profile, requirements({ field: 'data' }), 'C'],
    ['unrelated sales field', profile, requirements({ field: 'sales', mustHave: [] }), 'D'],
    ['other field', profile, requirements({ field: 'other', mustHave: [] }), 'D'],
    ['null requirements', profile, null, null],
    ['undefined requirements', profile, undefined, null],
    ['unclear field', profile, requirements({ field: 'unclear' }), null],
    [
      'overqualified lead profile for junior job',
      { ...profile, level: 'lead' },
      requirements({ level: 'junior' }),
      'B',
    ],
  ])('%s', (_name, givenProfile, givenRequirements, expected) => {
    expect(gradeJob(givenProfile, givenRequirements)).toBe(expected)
  })

  test('related fields are symmetric and all exist', () => {
    const ids = new Set(FIELDS.map((field) => field.id))
    for (const field of FIELDS) {
      for (const related of field.related) {
        expect(ids.has(related)).toBe(true)
        const other = FIELDS.find((entry) => entry.id === related)
        expect(other?.related.includes(field.id)).toBe(true)
      }
    }
  })
})

describe('withGrades', () => {
  test('returns the same array without a profile', () => {
    const items = [{ jobs: [] }]

    expect(withGrades(items, null)).toBe(items)
  })

  test('adds a grade to every job without mutating the input', () => {
    const job: Job = {
      id: 1,
      title: 'Developer',
      url: 'https://example.com/jobs/1',
      isNew: false,
      openApplication: false,
      remote: '',
      skills: [],
      otherPlaces: [],
      requirements: requirements(),
    }
    const items = [{ jobs: [job] }]

    const graded = withGrades(items, profile)

    expect(graded[0].jobs[0].grade).toBe('A')
    expect(items[0].jobs[0].grade).toBeUndefined()
    expect(graded).not.toBe(items)
    expect(graded[0]).not.toBe(items[0])
  })

  test('marks jobs without requirements as not graded', () => {
    const job: Job = {
      id: 1,
      title: 'Developer',
      url: 'https://example.com/jobs/1',
      isNew: false,
      openApplication: false,
      remote: '',
      skills: [],
      otherPlaces: [],
      requirements: null,
    }

    expect(withGrades([{ jobs: [job] }], profile)[0].jobs[0].grade).toBeNull()
  })
})
