import { GRADES } from './grade'
import type { Job } from './types'

export default function GradeBadge({ grade }: { grade: Job['grade'] }) {
  const info = GRADES.find((entry) => entry.grade === grade)
  if (!info) {
    return <span className="tag tag-grade-none">Not graded</span>
  }
  return (
    <span className={`grade-badge grade-${info.grade.toLowerCase()}`}>
      <span className="grade-badge-letter">{info.grade}</span>
      {info.label}
    </span>
  )
}
