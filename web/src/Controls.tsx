import { useState } from 'react'
import type { SkillCount } from './filter'
import { STATUS, STATUS_ORDER } from './geo'
import { parseSource, SOURCE_LABEL, SOURCE_ORDER } from './source'
import type { Grade, HiringStatus, Source } from './types'

const GRADES: { grade: Grade; label: string }[] = [
  { grade: 'A', label: 'Strong match' },
  { grade: 'B', label: 'Good fit' },
  { grade: 'C', label: 'Long shot' },
  { grade: 'D', label: 'No connection' },
]

function ChevronIcon() {
  return (
    <svg
      viewBox="0 0 24 24"
      width="18"
      height="18"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="m18 15-6-6-6 6" />
    </svg>
  )
}

type Props = {
  source: Source
  onSourceChange: (source: Source) => void
  query: string
  onQueryChange: (value: string) => void
  statuses: ReadonlySet<HiringStatus>
  onToggleStatus: (status: HiringStatus) => void
  hasProfile: boolean
  grades: ReadonlySet<Grade>
  onToggleGrade: (grade: Grade) => void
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
  hasProfile,
  grades,
  onToggleGrade,
  availableSkills,
  skills,
  onToggleSkill,
  onClearSkills,
  shown,
  total,
}: Props) {
  const [collapsed, setCollapsed] = useState(false)
  const [skillFilter, setSkillFilter] = useState('')
  const term = skillFilter.trim().toLowerCase()
  const visibleSkills = availableSkills.filter(({ skill }) => skill.toLowerCase().includes(term))

  return (
    <div className="controls">
      <div className="controls-bar">
        <input
          type="search"
          className="controls-search"
          placeholder="Search Companies, addresses, Jobs…"
          aria-label="Search by Company, address, postal code, Careers page or Job title"
          value={query}
          onChange={(event) => onQueryChange(event.target.value)}
        />
        <button
          type="button"
          className="controls-toggle"
          aria-expanded={!collapsed}
          aria-controls="controls-filters"
          aria-label={collapsed ? 'Show filters' : 'Hide filters'}
          title={collapsed ? 'Show filters' : 'Hide filters'}
          onClick={() => setCollapsed((value) => !value)}
        >
          <ChevronIcon />
        </button>
      </div>
      <div id="controls-filters" className="controls-filters" inert={collapsed}>
        <div className="controls-filters-inner">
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
          {hasProfile ? (
            <fieldset className="statuses" aria-label="Grade">
              {GRADES.map(({ grade, label }) => (
                <label key={grade}>
                  <input
                    type="checkbox"
                    checked={grades.has(grade)}
                    onChange={() => onToggleGrade(grade)}
                  />
                  {grade} {label}
                </label>
              ))}
            </fieldset>
          ) : null}
          <p className="controls-count" aria-live="polite">
            {shown} of {total} Locations
          </p>
        </div>
      </div>
    </div>
  )
}
