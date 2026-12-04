// OwnCMS's mark: OwnMail's rounded square with its round cut-out, holding a page with two blocks of
// content. The same shapes as docs/images/owncms-icon-*.svg and public/favicon.svg, drawn in the
// text colour so it follows the theme.
export function BrandMark() {
  return (
    <svg className="brand-mark" viewBox="0 0 32 32" aria-hidden="true" fill="currentColor">
      <path
        fillRule="evenodd"
        d="M11 2h10a9 9 0 0 1 9 9v10a9 9 0 0 1-9 9H11a9 9 0 0 1-9-9V11a9 9 0 0 1 9-9Z M16 6.5a9.5 9.5 0 1 0 0 19 9.5 9.5 0 1 0 0-19Z"
      />
      <path
        fillRule="evenodd"
        d="M12 9.5h8a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2h-8a2 2 0 0 1-2-2v-9a2 2 0 0 1 2-2Zm.5 2.5v8h7v-8Z"
      />
      <rect x="14" y="13.5" width="4" height="2.5" rx=".5" />
      <rect x="14" y="17" width="4" height="1.5" rx=".5" />
    </svg>
  )
}

// The product's name with its mark, on the sign-in screens and in the sidebar.
export function Brand({ href }: { href?: string }) {
  const content = (
    <>
      <BrandMark />
      <span className="brand-name">OwnCMS</span>
    </>
  )
  return href ? (
    <a className="brand" href={href}>
      {content}
    </a>
  ) : (
    <span className="brand">{content}</span>
  )
}
