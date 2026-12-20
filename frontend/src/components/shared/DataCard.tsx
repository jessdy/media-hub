import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'

type Props = {
  title: string
  description: ReactNode
  count?: number
  action?: ReactNode
  children: ReactNode
  delay?: number
  className?: string
  contentClassName?: string
}

export function DataCard({ title, description, count, action, children, delay = 260, className, contentClassName }: Props) {
  return (
    <Card
      className={cn('reveal gap-0 overflow-hidden py-0 shadow-card', className)}
      style={{ animationDelay: `${delay}ms` }}
    >
      <CardHeader className="gap-1 border-b py-4 [.border-b]:pb-4">
        <CardTitle className="flex items-center gap-2 text-[15px]">
          {title}
          {count !== undefined && (
            <span className="rounded-full bg-muted px-2 py-0.5 font-mono text-[11px] font-medium text-muted-foreground tabular-nums">
              {count}
            </span>
          )}
        </CardTitle>
        <CardDescription className="text-xs">{description}</CardDescription>
        {action && <CardAction className="self-center">{action}</CardAction>}
      </CardHeader>
      <CardContent className={cn('px-0', contentClassName)}>{children}</CardContent>
    </Card>
  )
}
