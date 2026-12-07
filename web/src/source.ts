import type { Source } from './types'

export const SOURCE_LABEL: Record<Source, string> = {
  members: 'Teknologiateollisuus members',
  thehub: 'TheHub',
}

export const SOURCE_ORDER: Source[] = ['members', 'thehub']

export function parseSource(value: string | null): Source {
  return value === 'thehub' ? 'thehub' : 'members'
}
