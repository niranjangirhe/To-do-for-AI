export function Mark() {
  return (
    <svg className="mark" viewBox="0 0 64 64" aria-hidden="true">
      <rect x="6" y="6" width="52" height="52" rx="12" fill="var(--paper-2)" stroke="var(--ink)" strokeWidth="4" />
      <path
        d="M18 33l9 9 19-21"
        fill="none"
        stroke="var(--accent)"
        strokeWidth="7"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  )
}

export function AppleIcon() {
  return (
    <svg className="btn-icon" viewBox="0 0 20 20" fill="currentColor" aria-hidden="true">
      <path d="M14.7 10.6c0-2 1.6-3 1.7-3.1-.9-1.4-2.4-1.6-2.9-1.6-1.2-.1-2.4.7-3 .7-.6 0-1.6-.7-2.6-.7-1.3 0-2.6.8-3.3 2-1.4 2.4-.4 6 1 8 .7 1 1.5 2 2.5 2 1 0 1.4-.6 2.6-.6s1.6.6 2.6.6c1.1 0 1.8-1 2.4-2 .8-1.1 1.1-2.2 1.1-2.3 0-.1-2.1-.8-2.1-3zM12.7 4.6c.5-.7.9-1.6.8-2.6-.8 0-1.8.5-2.3 1.2-.5.6-.9 1.6-.8 2.5.9.1 1.8-.4 2.3-1.1z" />
    </svg>
  )
}

export function WindowsIcon() {
  return (
    <svg className="btn-icon" viewBox="0 0 20 20" fill="currentColor" aria-hidden="true">
      <path d="M2.5 4.2 9.3 3.3v6.2H2.5V4.2zm7.8-1L17.5 2v7.5h-7.2V3.2zM2.5 10.5h6.8v6.2l-6.8-.9v-5.3zm7.8 0h7.2V18l-7.2-1v-6.5z" />
    </svg>
  )
}
