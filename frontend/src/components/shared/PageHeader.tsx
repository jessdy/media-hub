import type { ReactNode } from 'react'

type Props = {
  index: string
  eyebrow: string
  title: string
  description?: string
  actions?: ReactNode
}

export function PageHeader({ index, eyebrow, title, description, actions }: Props) {
  return (
    <header className="reveal flex flex-wrap items-end justify-between gap-x-6 gap-y-4 border-b border-border/80 pb-6">
      <div className="min-w-0">
        <p className="flex items-center gap-2 font-mono text-[11px] font-medium uppercase tracking-[0.2em] text-primary/80">
          <span className="text-warning">{index}</span>
          <span className="h-px w-6 bg-primary/30" />
          {eyebrow}
        </p>
        <h1 className="mt-2.5 font-display text-[2.1rem] font-bold leading-[1.15] tracking-tight">{title}</h1>
        {description && <p className="mt-2 max-w-2xl text-sm leading-relaxed text-muted-foreground">{description}</p>}
      </div>
      {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
    </header>
  )
}
