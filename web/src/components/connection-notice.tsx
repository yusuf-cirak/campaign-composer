import { Alert, AlertDescription, AlertTitle } from './ui/alert'

const time = new Intl.DateTimeFormat('tr-TR', { timeStyle: 'medium' })

type Props = { lost: boolean; contractBroken: boolean; updatedAt: number; sending: boolean }

export function ConnectionNotice({ lost, contractBroken, updatedAt, sending }: Props) {
  if (!lost && !contractBroken) return null
  const lastUpdate = `Ekrandaki bilgiler ${time.format(updatedAt)} itibarıyla.`
  return (
    <Alert role={undefined} className="mx-auto w-[calc(100%-2rem)] max-w-300">
      {/* Only this is read aloud: the time below changes with every poll. */}
      <AlertTitle role="status">
        {lost ? 'Bağlantı koptu, yeniden bağlanılıyor' : 'Yeni bilgiler okunamadı'}
      </AlertTitle>
      <AlertDescription>
        {sending ? 'Gönderim bu ekrandan bağımsız sürer. ' : null}
        {lost ? lastUpdate : `Sunucudan beklenmeyen bir yanıt geldi. ${lastUpdate}`}
      </AlertDescription>
    </Alert>
  )
}
