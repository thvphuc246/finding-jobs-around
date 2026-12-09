export default function BrandMark({ size }: { size: number }) {
  return (
    <svg
      viewBox="0 0 24 24"
      width={size}
      height={size}
      fill="none"
      strokeWidth="1.6"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <g stroke="#4fd1a5">
        <path d="M12 19.5c4-4.5 6-7.8 6-10.5a6 6 0 1 0-12 0c0 2.7 2 6 6 10.5z" />
        <path d="M4.4 4.8a9.4 9.4 0 0 0 0 7.6M19.6 4.8a9.4 9.4 0 0 1 0 7.6" />
        <path d="M6.4 17.8a7.2 7.2 0 0 0 11.2 0" />
      </g>
      <g stroke="#f5b942">
        <rect x="8.8" y="6.9" width="6.4" height="4.4" rx="1.1" />
        <path d="M10.6 6.9V5.9a1.4 1.4 0 0 1 2.8 0v1" />
      </g>
    </svg>
  )
}
