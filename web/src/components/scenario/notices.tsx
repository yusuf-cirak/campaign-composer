import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { useEffect, useState } from 'react'
import { runListQuery } from '@/api/scenario'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { blockerTexts } from '@/lib/scenario-texts'

export function BlockerNotice({ blocker }: { blocker: string }) {
  const { data: runs } = useQuery({ ...runListQuery, enabled: blocker === 'run_active', refetchInterval: 5_000 })
  const active = blocker === 'run_active' ? runs?.find((run) => run.status === 'running') : undefined
  const { title, text } = blockerTexts[blocker] ?? {
    title: 'Şu an koşu başlatılamıyor',
    text: 'Bu ekran kendisi yenilenir.',
  }
  return (
    <Alert role="status">
      <AlertTitle>{title}</AlertTitle>
      <AlertDescription className="text-foreground">
        {text}{' '}
        {active ? (
          <Link to="/scenario" search={{ run: active.id }} className="underline underline-offset-4">
            Süren koşuyu aç
          </Link>
        ) : null}
      </AlertDescription>
    </Alert>
  )
}

const commands = [
  {
    system: 'Windows',
    command: '$env:SCC_DOCKER_SOCKET="//var/run/docker.sock"; docker compose up -d',
  },
  { system: 'Mac ve Linux', command: 'SCC_DOCKER_SOCKET=/var/run/docker.sock docker compose up -d' },
]

export function DockerNotice() {
  return (
    <Alert role={undefined}>
      <AlertTitle>Servis öldüren arızalar seçilemiyor</AlertTitle>
      <AlertDescription className="text-foreground">
        <p>
          Docker'a erişim yok. Diğer arızalar çalışır. Açmak için proje klasöründe şu komutu çalıştır
          (Windows'ta PowerShell ile), sonra bu ekrana dön:
        </p>
        <dl className="grid gap-2">
          {commands.map(({ system, command }) => (
            <div key={system} className="grid items-center gap-x-3 sm:grid-cols-[6.5rem_minmax(0,1fr)_auto]">
              <dt>{system}</dt>
              <dd className="contents">
                <code className="overflow-x-auto rounded-md bg-background px-2 py-1.5 whitespace-nowrap">
                  {command}
                </code>
                <CopyButton system={system} text={command} />
              </dd>
            </div>
          ))}
        </dl>
      </AlertDescription>
    </Alert>
  )
}

function CopyButton({ system, text }: { system: string; text: string }) {
  const [answer, setAnswer] = useState<string | null>(null)
  useEffect(() => {
    if (!answer) return
    const timer = setTimeout(() => setAnswer(null), 2_000)
    return () => clearTimeout(timer)
  }, [answer])

  async function copy() {
    try {
      await navigator.clipboard.writeText(text)
      setAnswer('Kopyalandı')
    } catch {
      setAnswer('Kopyalanamadı, metni seç')
    }
  }
  return (
    <Button variant="ghost" size="quiet" className="justify-self-start" onClick={() => void copy()}>
      <span aria-live="polite">
        {answer ?? 'Kopyala'}
        <span className="sr-only">: {system} komutu</span>
      </span>
    </Button>
  )
}
