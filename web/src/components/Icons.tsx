import type { ReactNode, SVGProps } from 'react'

type IconProps = SVGProps<SVGSVGElement> & { size?: number }

const svg = (el: ReactNode) => ({ size = 16, ...rest }: IconProps) => (
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth={1.5}
    strokeLinecap="round" strokeLinejoin="round" aria-hidden="true" {...rest}>{el}</svg>
)

export function BrandMark({ size = 20, ...rest }: IconProps) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" aria-hidden="true" {...rest}>
      <rect width="24" height="24" rx="6.5" fill="currentColor" />
      <path d="M7.75 13.75L12 9.25l4.25 4.5" stroke="var(--ink-contrast)" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  )
}

export function TriangleUpIcon({ size = 12, ...rest }: IconProps) {
  return <svg width={size} height={size} viewBox="0 0 16 16" aria-hidden="true" {...rest}><path d="M8 4l4.5 6.5h-9z" fill="currentColor" /></svg>
}

export const ChevronUpIcon = svg(<path d="M4.25 9.75 8 6l3.75 3.75" />)
export const ChevronDownIcon = svg(<path d="M4.25 6.25 8 10l3.75-3.75" />)
export const SearchIcon = svg(<><circle cx="7.25" cy="7.25" r="4.5" /><path d="m10.75 10.75 2.75 2.75" /></>)
export const XIcon = svg(<path d="m4.5 4.5 7 7M11.5 4.5l-7 7" />)
export const CommentIcon = svg(<path d="M3 4.75A1.75 1.75 0 0 1 4.75 3h6.5A1.75 1.75 0 0 1 13 4.75v4.5A1.75 1.75 0 0 1 11.25 11H6.5L3.5 13.5V11H4.75A1.75 1.75 0 0 1 3 9.25v-4.5Z" />)
export const PlusIcon = svg(<path d="M8 3.5v9M3.5 8h9" />)
export const ArrowLeftIcon = svg(<path d="M12.5 8H3.75M7.25 4.5 3.75 8l3.5 3.5" />)
export const ArrowRightIcon = svg(<path d="M3.5 8h8.75M8.75 4.5 12.25 8l-3.5 3.5" />)
export const SunIcon = svg(<><circle cx="8" cy="8" r="2.75" /><path d="M8 1.75v1.25M8 13v1.25M1.75 8H3M13 8h1.25M3.58 3.58l.88.88M11.54 11.54l.88.88M12.42 3.58l-.88.88M4.46 11.54l-.88.88" /></>)
export const MoonIcon = svg(<path d="M13.25 9.65A5.5 5.5 0 0 1 6.35 2.75a5.5 5.5 0 1 0 6.9 6.9Z" />)
export const MonitorIcon = svg(<><rect x="2.25" y="2.75" width="11.5" height="8" rx="1.5" /><path d="M5.5 13.25h5M8 10.75v2.5" /></>)
export const MailIcon = svg(<><rect x="2.25" y="3.5" width="11.5" height="9" rx="1.75" /><path d="m3 4.5 5 3.75L13 4.5" /></>)
export const BellIcon = svg(<><path d="M8 2.5A4.5 4.5 0 0 0 3.5 7v3L2.3 12.2a.8.8 0 0 0 .7 1.3h10a.8.8 0 0 0 .7-1.3L12.5 10V7A4.5 4.5 0 0 0 8 2.5Z" /><path d="M6.5 14a1.5 1.5 0 0 0 3 0" /></>)
export const SparkleIcon = svg(<path d="M8 2.25 9.35 6.1 13.25 7.5 9.35 8.9 8 12.75 6.65 8.9 2.75 7.5 6.65 6.1 8 2.25Z" />)
export const CheckIcon = svg(<path d="m3.5 8.5 3 3 6-6.5" />)
export const LockIcon = svg(<><rect x="3.5" y="7.25" width="9" height="6" rx="1.5" /><path d="M5.5 7.25V5.5a2.5 2.5 0 0 1 5 0v1.75" /></>)
export const SlidersIcon = svg(<><path d="M2.5 4.75h11M2.5 11.25h11" /><circle cx="5.5" cy="4.75" r="1.5" fill="var(--surface)" /><circle cx="10.5" cy="11.25" r="1.5" fill="var(--surface)" /></>)
export const PencilIcon = svg(<path d="m10.25 3 2.75 2.75M3 13l.75-2.75 6.5-6.5 2.75 2.75-6.5 6.5L3 13Z" />)
export const ImageIcon = svg(<><rect x="2.25" y="3" width="11.5" height="10" rx="1.75" /><circle cx="5.75" cy="6.25" r="1" fill="currentColor" stroke="none" /><path d="m2.75 11.25 3.25-3 2.25 2 2-1.75 3 2.75" /></>)
export const MoreIcon = svg(<><circle cx="3.5" cy="8" r="1" fill="currentColor" stroke="none" /><circle cx="8" cy="8" r="1" fill="currentColor" stroke="none" /><circle cx="12.5" cy="8" r="1" fill="currentColor" stroke="none" /></>)
