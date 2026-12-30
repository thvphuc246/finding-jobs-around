import { GRADES } from './grade'
import type { Grade } from './types'

function TargetIcon() {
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
      <circle cx="12" cy="12" r="10" />
      <circle cx="12" cy="12" r="6" />
      <circle cx="12" cy="12" r="2" />
    </svg>
  )
}

export default function GradeFilter({
  counts,
  selected,
  onToggle,
  onClear,
}: {
  counts: Record<Grade, number>
  selected: ReadonlySet<Grade>
  onToggle: (grade: Grade) => void
  onClear: () => void
}) {
  return (
    <fieldset className="grades" aria-label="Grade">
      <div className="grades-header">
        <span className="grades-icon">
          <TargetIcon />
        </span>
        <div className="grades-heading">
          <p className="grades-title">Your Profile. Your possibilities.</p>
          <p className="grades-text">Choose how closely a Job should match your Profile.</p>
        </div>
        <button
          type="button"
          className="controls-skills-clear"
          aria-label="Clear Grades"
          onClick={onClear}
          disabled={selected.size === 0}
        >
          Clear
        </button>
      </div>
      <div className="grades-grid">
        {GRADES.map(({ grade, label, description }) => (
          <label key={grade} className={`grade-card grade-${grade.toLowerCase()}`}>
            <span className="grade-card-row">
              <span className="grade-letter">{grade}</span>
              <input
                type="checkbox"
                checked={selected.has(grade)}
                onChange={() => onToggle(grade)}
              />
            </span>
            <span className="grade-card-title">{label}</span>
            <span className="grade-card-text">{description}</span>
            <span className="grade-card-row grade-card-footer">
              <span>
                <strong>{counts[grade]}</strong> Job{counts[grade] === 1 ? '' : 's'}
              </span>
              <span className="grade-bars" aria-hidden="true">
                <i />
                <i />
                <i />
                <i />
              </span>
            </span>
          </label>
        ))}
      </div>
    </fieldset>
  )
}
