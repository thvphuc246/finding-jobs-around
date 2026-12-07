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
  shown,
  total,
}: Props) {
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
