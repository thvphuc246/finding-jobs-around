import type { Consent } from './storage'

type Props = { onChoose: (consent: Consent) => void }

export default function StorageConsent({ onChoose }: Props) {
  return (
    <section className="consent" aria-label="Storage choice">
      <p>
        No cookies or tracking. May this browser remember your map position and that you closed the
        guide?
      </p>
      <div className="consent-actions">
        <button type="button" className="button-secondary" onClick={() => onChoose('rejected')}>
          Reject
        </button>
        <button type="button" className="button-primary" onClick={() => onChoose('accepted')}>
          Accept
        </button>
      </div>
    </section>
  )
}
