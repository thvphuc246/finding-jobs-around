export default function BrandMark({ size }: { size: number }) {
  return (
    <svg
      viewBox="0 0 28 28"
      width={size}
      height={size}
      fill="none"
      stroke="currentColor"
      strokeWidth="1.7"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="M10 7V5.5A1.5 1.5 0 0 1 11.5 4h5A1.5 1.5 0 0 1 18 5.5V7" />
      <path d="M13 22H6a2 2 0 0 1-2-2V9a2 2 0 0 1 2-2h16a2 2 0 0 1 2 2v4M4 12l9 3M24 12l-2 1M12 14v3" />
      <circle cx="19" cy="19" r="4" />
      <path d="m22 22 3 3" />
    </svg>
  )
}
