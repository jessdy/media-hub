import { useEffect, useState } from 'react'
import { Loader2 } from 'lucide-react'
import { Button } from '@/components/ui/button'

type Bootstrap = {
  ok: boolean
  iframe_url: string
}

export default function StudioPage() {
  const [src, setSrc] = useState('')
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)

  const load = async () => {
    setLoading(true)
    setError('')
    try {
      const res = await fetch('/api/studio/bootstrap')
      const data = (await res.json()) as Bootstrap & { error?: string }
      if (!res.ok || !data.iframe_url) {
        throw new Error(data.error || '创作暂时不可用')
      }
      setSrc(data.iframe_url || '/dsh/')
    } catch (err) {
      setSrc('')
      setError(err instanceof Error ? err.message : '创作暂时不可用')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void load()
  }, [])

  if (loading) {
    return (
      <div className="flex h-full min-h-0 items-center justify-center gap-2 text-sm text-muted-foreground">
        <Loader2 className="size-4 animate-spin" />
        正在打开创作…
      </div>
    )
  }

  if (error) {
    return (
      <div className="flex h-full min-h-0 flex-col items-center justify-center gap-3 px-6 text-center">
        <p className="text-sm text-muted-foreground">{error}</p>
        <Button type="button" variant="outline" onClick={() => { void load() }}>
          重试
        </Button>
      </div>
    )
  }

  return (
    <iframe
      title="沫沫工作台 创作"
      src={src}
      className="block h-full min-h-0 w-full border-0 bg-background"
      allow="clipboard-read; clipboard-write"
    />
  )
}
