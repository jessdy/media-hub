import type { ReactNode } from 'react'
import type { LucideIcon } from 'lucide-react'
import { Skeleton } from '@/components/ui/skeleton'
import { TableCell, TableRow } from '@/components/ui/table'

const widths = ['w-32', 'w-20', 'w-24', 'w-16', 'w-28', 'w-20', 'w-16']

export function TableSkeleton({ cols, rows = 4 }: { cols: number; rows?: number }) {
  return (
    <>
      {Array.from({ length: rows }, (_, r) => (
        <TableRow key={r} className="hover:bg-transparent">
          {Array.from({ length: cols }, (_, c) => (
            <TableCell key={c}>
              <Skeleton className={`h-4 ${widths[(r + c) % widths.length]}`} />
            </TableCell>
          ))}
        </TableRow>
      ))}
    </>
  )
}

type EmptyProps = {
  cols: number
  icon: LucideIcon
  title: string
  description?: string
  action?: ReactNode
}

export function TableEmpty({ cols, icon: Icon, title, description, action }: EmptyProps) {
  return (
    <TableRow className="hover:bg-transparent">
      <TableCell colSpan={cols} className="py-14">
        <div className="mx-auto flex max-w-sm flex-col items-center text-center">
          <span className="grid size-11 place-items-center rounded-full border border-dashed border-primary/30 bg-accent/60 text-primary">
            <Icon className="size-5" />
          </span>
          <p className="mt-3 font-medium">{title}</p>
          {description && <p className="mt-1 text-sm whitespace-normal text-muted-foreground">{description}</p>}
          {action && <div className="mt-4">{action}</div>}
        </div>
      </TableCell>
    </TableRow>
  )
}
