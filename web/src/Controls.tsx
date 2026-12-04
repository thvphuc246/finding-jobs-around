import { STATUS, STATUS_ORDER } from './geo'
import type { HiringStatus } from './types'

type Props = {
  query: string
  onQueryChange: (value: string) => void
  statuses: ReadonlySet<HiringStatus>
  onToggleStatus: (status: HiringStatus) => void
  shown: number
  total: number
}

export default function Controls({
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
