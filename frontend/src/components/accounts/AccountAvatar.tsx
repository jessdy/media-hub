import { useState } from 'react'
import type { Account } from '@/api/client'
import { PlatformLogo } from '@/components/shared/PlatformLogo'

export function AccountAvatar({ account }: { account: Account }) {
  const [failed, setFailed] = useState(false)
  const url = account.meta?.avatar_url
  if (url && !failed) {
    return (
      <img
        src={url}
        alt=""
        referrerPolicy="no-referrer"
        onError={() => setFailed(true)}
        className="size-12 shrink-0 rounded-full object-cover"
      />
    )
  }
  return <PlatformLogo platform={account.platform} decorative className="size-12 rounded-[14px]" />
}
