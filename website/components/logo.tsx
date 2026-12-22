/** The emberd mark. The two upper bars take the surrounding text color, so it
 *  reads on light and dark surfaces alike; the base bar is always ember. */
export function Logo({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 134 117" fill="none" className={className} aria-hidden>
      <path d="M0 17L66.7.3l66.6 16.7v16.7L66.7 50.3 0 33.7V17Z" fill="currentColor" />
      <path d="M0 50.3L66.7 67l66.6-16.7V67L66.7 83.7 0 67V50.3Z" fill="currentColor" />
      <path d="M0 83.7l66.7 16.6 66.6-16.6v16.6L66.7 117 0 100.3V83.7Z" fill="#f05a26" />
    </svg>
  );
}
