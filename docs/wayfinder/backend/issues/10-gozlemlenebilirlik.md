# İz, log ve metrik

Type: grilling
Status: resolved
Blocked by: 01, 02, 06

## Question

Her katman izlenir. Bu, kod tekrarı ve gürültü olmadan nasıl yapılır?

- Span'ler: HTTP, use case, SQL, Valkey, River, AI, provider. Use case span'i tek yerden mi açılır, her metotta mı?
- D33 izleri kişi başına değil batch başına tutar. "Her şeyin trace'i" bu sınırla nasıl bağdaşır?
- Kopan akış: istek → River işi → provider → webhook. Hangisi aynı iz, hangisi span bağlantısı?
- Loglar kampanya, üretim, kanal ve batch bilgisini `context`'ten kendiliğinden alır; trace ve span kimliği eklenir. Aynı alan elle tekrar yazılmaz, aynı hata birden çok katmanda loglanmaz.
- Saniyelik SSE okuması ve boş periyodik işler izleri doldurmamalıdır.
- Metrikler: OTLP ve `/metrics` aynı ölçümü iki kez saymadan nasıl sunulur?
- Prompt, telefon ve email'in log ve span'e girmemesi nasıl garanti edilir ve test edilir?

"River, Fiber ve loglama araçlarının doğrulanması" araştırmasından gelenler:

- **Tek iz mi, link mi?** Spec §11 tek iz gibi okunuyor, `otelriver` ayrı iz açıp link veriyor. Öneri: `ai.generate` ve hazırlama aynı izde, gönderim turları link ile. Turlar birbirinin altına girerse iz hiç bitmez.
- **Ortak alanlar:** Context'te tek anahtar; span, OTLP logu ve stdout onu okur. Resmi bir örnek değildir, testle korunur.
- River'ın kendi hata kaydında iz yoktur; iş hatasını bizim middleware'imiz loglar.
- `otelpgx` parametreleri ve `valkeyotel` komut içeriğini yazmaz; bu ayarlar kapalı kalır, yoksa telefon, email ve metin sızar.
- AI metninin her parçası bir `XADD` span'i açar. Parçalar birleştirilsin mi, span kapatılsın mı?
- SSE akışının süresi span'de görünmez, gerekirse metrik olur.

"Clean architecture'ın klasör ve katman yapısı" kararından gelenler:

- `application` yalnızca OpenTelemetry ve zap API'sini kullanır, kurulum `infrastructure/telemetry` içindedir. Ortak alanları context'e ekleyen küçük yardımcı nerede durur?

"Hata yönetimi" kararından gelenler:

- River işin hatasını kendisi de loglar; bizim kaydımızla çift olmaması için ne yapılmalı?
- `otelriver` hata metnini span durumuna yazar. Metin temizdir (D58), ama bu testle korunmalıdır.

## Answer

Karar: D61. Elenen seçenekler ve ölçümler: [ADR 0034](../../../adr/0034-gozlemlenebilirlik.md). Sayfa, izler, loglar ve metrikler: [spec §11](../../../spec.md); kod karşılığı: [design/backend.md](../../../design/backend.md), İz ve log.

- **Kullanıcının şartı:** "X kampanyasını oluşturdum, ona ne oldu?" sorusu tek yerden cevaplanır. Ortak kimlik `campaign_id`'dir.
- **İz sınırı:** İstek, batch ve webhook ayrı izlerdir; kampanya kimliği ve linkler birleştirir.
- **Span'ler:** Anlamlı her adımda. Her AI denemesi ayrı görünür.
- **Ortak alanlar:** `internal/obs` paketi, context'e bir kez yazar.
- **Çift kayıt:** River'ın logger'ı `warn` düzeyindedir.
- **Kişisel veri:** Benzersiz değerlerle yapılan tuzak testi bütün çıktıları arar.
- **Denenmedi:** Hazır dashboard ve uygulamanın kendi verisi; [15: Hazır dashboard ve izler](../../../issues/15-gozlemlenebilirlik.md) içindedir.
