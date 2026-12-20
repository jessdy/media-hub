import { cn } from '@/lib/utils'
import { platformLabel, type Platform } from '@/api/client'
import { PlatformLogo } from '@/components/shared/PlatformLogo'

export function PlatformMark({ platform, size = 'sm' }: { platform?: Platform; size?: 'sm' | 'lg' }) {
  if (!platform) {
    return (
      <span
        aria-hidden
        className={cn(
          'grid shrink-0 place-items-center rounded-[5px] bg-[#8a9087] text-white',
          size === 'lg' ? 'size-9 rounded-lg text-sm' : 'size-5 text-[10px]',
        )}
      >
        ?
      </span>
    )
  }
  return (
    <PlatformLogo
      platform={platform}
      decorative
      className={size === 'lg' ? 'size-9 rounded-lg' : 'size-5 rounded-[5px]'}
    />
  )
}

export function PlatformBadge({ platform, className }: { platform?: Platform; className?: string }) {
  return (
    <span className={cn('inline-flex items-center gap-2 text-sm', className)}>
      <PlatformMark platform={platform} />
      {platform ? platformLabel[platform] ?? platform : '未知平台'}
    </span>
  )
}
