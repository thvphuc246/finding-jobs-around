import { useState } from 'react'
import type { SkillCount } from './filter'
import { STATUS, STATUS_ORDER } from './geo'
import { parseSource, SOURCE_LABEL, SOURCE_ORDER } from './source'
import type { HiringStatus, Source } from './types'

type Props = {
  source: Source
  onSourceChange: (source: Source) => void
  query: string
  onQueryChange: (value: string) => void
  statuses: ReadonlySet<HiringStatus>
  onToggleStatus: (status: HiringStatus) => void
  availableSkills: SkillCount[]
  skills: ReadonlySet<string>
  onToggleSkill: (skill: string) => void
  onClearSkills: () => void
  shown: number
  total: number
}

export default function Controls({
  source,
  onSourceChange,
  query,
  onQueryChange,
  statuses,
  onToggleStatus,
  availableSkills,
  skills,
  onToggleSkill,
  onClearSkills,
  shown,
  total,
}: Props) {
  const [skillFilter, setSkillFilter] = useState('')
  const term = skillFilter.trim().toLowerCase()
  const visibleSkills = availableSkills.filter(({ skill }) => skill.toLowerCase().includes(term))

  return (
    <div className="controls">
      <input
        type="search"
        className="controls-search"
        placeholder="Search Companies, addresses, Jobs…"
        aria-label="Search by Company, address, postal code, Careers page or Job title"
        value={query}
        onChange={(event) => onQueryChange(event.target.value)}
      />
      <select
        className="controls-source"
        aria-label="Source"
        value={source}
        onChange={(event) => onSourceChange(parseSource(event.target.value))}
      >
        {SOURCE_ORDER.map((option) => (
          <option key={option} value={option}>
            {SOURCE_LABEL[option]}
          </option>
        ))}
      </select>
      <details className="controls-skills">
        <summary>{skills.size > 0 ? `Skills (${skills.size})` : 'Skills'}</summary>
        <div className="controls-skills-body">
          <input
            type="search"
            placeholder="Filter skills"
            aria-label="Filter skills"
            value={skillFilter}
            onChange={(event) => setSkillFilter(event.target.value)}
          />
          {visibleSkills.length === 0 ? (
            <p className="controls-skills-empty">No skills found yet</p>
          ) : (
            <div className="controls-skills-list">
              {visibleSkills.map(({ skill, count }) => (
                <label key={skill}>
                  <input
                    type="checkbox"
                    checked={skills.has(skill)}
                    onChange={() => onToggleSkill(skill)}
                  />
                  {skill} ({count})
                </label>
              ))}
            </div>
          )}
          <button
            type="button"
            className="controls-skills-clear"
            onClick={onClearSkills}
            disabled={skills.size === 0}
          >
            Clear
          </button>
        </div>
      </details>
      <fieldset className="statuses" aria-label="Hiring status">
        {STATUS_ORDER.map((status) => (
          <label key={status}>
            <input
              type="checkbox"
              checked={statuses.has(status)}
              onChange={() => onToggleStatus(status)}
            />
            <span
              className="swatch"
              style={{
                background: STATUS[status].color,
                borderColor: STATUS[status].stroke ?? STATUS[status].color,
              }}
            />
            {STATUS[status].label}
          </label>
        ))}
      </fieldset>
      <p className="controls-count" aria-live="polite">
        {shown} of {total} Locations
      </p>
    </div>
  )
}
