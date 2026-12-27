# Use case'lerin biçimi ve adları

Type: grilling
Status: resolved

## Question

`application` içinde bir use case neye benzer ve klasöre bakan biri sistemin ne yaptığını nasıl görür?

- wild-workouts'taki gibi her use case ayrı bir tip mi olur, yoksa konu başına bir servis mi?
- Yazan ve okuyan use case'ler `command` ve `query` diye ayrılır mı? `Snapshot` ve `Summary` nereye girer?
- Kullanıcının başlattığı iş ile worker'ın başlattığı iş ayrılır mı?
- İz, log ve metrik kodu use case'in içinden ayrılır mı, örneğin decorator ile?
- Store interface'leri use case başına mı tanımlanır?

## Answer

Kullanıcı 27 Aralık 2026'da onayladı. Yollar `backend/internal/` altındadır.

- **Biçim:** Use case bir metottur ve kendi dosyasındadır. wild-workouts'taki gibi ayrı tip açılmaz. Bu, ana örnekten bilinçli bir sapmadır: klasöre bakınca ne yapıldığını dosya adı gösterir, `edit` ve `start` gibi ortak yollar için fazladan nesne gerekmez. Bedeli, aynı tipin metotlarının birkaç dosyaya dağılmasıdır.
- **Ad:** Metot "fiil + nesne"dir, dosya aynı adı taşır. `SendTurn`, `Launch`, `EditSMS` gibi açık adlar kalır.

| Bugün | Yeni ad | Dosya |
|---|---|---|
| `Preparer.Run` | `PrepareRecipients` | `prepare_recipients.go` |
| `Canceller.Cancel` | `CancelChannel` | `cancel_channel.go` |
| `Canceller.Run` | `SkipWaiting` | `skip_waiting.go` |
| `Results.Process` | `ProcessWebhookEvents` | `process_webhook_events.go` |
| `Results.Check` | `Reconcile` | `reconcile.go` |
| `Inbox.Receive` | `StoreWebhookEvents` | `store_webhook_events.go` |
| `Cleanup.Run` | `DeleteOldRecords` | `delete_old_records.go` |
| `Generator.Run` | `Generate` | `generate.go` |
| `Service.Create` | `CreateCampaign` | `create_campaign.go` |

- **Okuma ve yazma:** `command/` ve `query/` klasörleri açılmaz. `campaign.Service` yalnızca değiştirir; yeni `campaign.Reader`, `Get` ve `List` metotlarını, `Snapshot` ve `Summary` tiplerini taşır.
- **Başlatan:** Kullanıcının ve worker'ın başlattığı işler ayrılmaz. Kimin başlattığı `presentation/httpapi` ve `presentation/worker` içinde görünür.
- **İz, log ve metrik:** Decorator kullanılmaz. Span açan iki satır use case'te kalır, uzun raporlama kodu aynı pakette `report.go` dosyasına gider. wild-workouts'un decorator'ı komutun tamamını loglar; bizde bu, isteği (`prompt`) loga yazardı.
- **Store interface'leri:** Her tip yalnızca kullandığı metotları ister. `campaign.Store` okuma ve yazma, `composer.Store` istek tarafı ve AI işi diye ayrılır. Ortak `Tx` interface'i bunun dışındadır; örnek akışta karara bağlanır.
