// The design's line icons, drawn on a 24-unit grid.

const paths = {
  search: 'M11 4a7 7 0 1 0 0 14 7 7 0 0 0 0-14M20 20l-4-4',
  plus: 'M12 5v14M5 12h14',
  sun: 'M12 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6M12 3v3M12 18v3M3 12h3M18 12h3M5.6 5.6l2.1 2.1M16.3 16.3l2.1 2.1M5.6 18.4l2.1-2.1M16.3 7.7l2.1-2.1',
  copy: 'M9 9h10v11H9zM15 9V4H5v11h4',
  close: 'M6 6l12 12M18 6L6 18',
  check: 'M5 12.5l4.5 4.5L19 7.5',
  back: 'M14 6l-6 6 6 6',
  down: 'M7 10l5 5 5-5',
  more: 'M5.5 12h.01M12 12h.01M18.5 12h.01',
  edit: 'M4 20l1-4L16.5 4.5l3 3L8 19zM14 7l3 3',
  trash: 'M5 7h14M10 7V4.5h4V7M7 7l1 13h8l1-13',
  folder: 'M4 6h5.5l2 2.5H20V19H4z',
  handoff: 'M4 9h14M14 5l4 4-4 4M20 16H7M10 13l-3 3 3 3',
  activity: 'M3 12h4l3-7 4 14 3-7h4',
  keyboard: 'M3 7h18v11H3zM7 11h.01M11 11h.01M15 11h.01M8 14.5h8',
  list: 'M4 7l1.5 1.5L8 6M4 15l1.5 1.5L8 14M12 7.5h8M12 15.5h8',
  offline: 'M4 4l16 16M5 12.5a10 10 0 0 1 4-2.4M19 12.5a10 10 0 0 0-5.5-2.8M8.5 16a5 5 0 0 1 5-1.2M12 19.5h.01M2 9a15 15 0 0 1 4-2.5M22 9A15 15 0 0 0 10.5 5.6',
  info: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18M12 11v5M12 8h.01',
  lock: 'M6 11h12v9H6zM8.5 11V8a3.5 3.5 0 0 1 7 0v3',
  needs: 'M12 21a9 9 0 1 0-8-5l-1 5 5-1a9 9 0 0 0 4 1M12 8v5M12 16h.01',
  running: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18M10 8.5l5.5 3.5-5.5 3.5z',
  ready: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18',
  done: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18M8 12.5l3 3 5-6',
}

export type IconName = keyof typeof paths

export function Icon({ name, size = 17, weight = 1.8 }: { name: IconName; size?: number; weight?: number }) {
  return (
    <svg
      className="icon"
      aria-hidden="true"
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={name === 'more' ? 2.6 : weight}
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <path d={paths[name]} />
    </svg>
  )
}
