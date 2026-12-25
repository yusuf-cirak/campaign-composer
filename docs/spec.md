# Smart Campaign Composer: Spec

Status: ready-for-agent

Kararlar [DECISIONS.md](../DECISIONS.md) dosyasında, elenen seçenekler [adr/](adr/) altındadır. Bu dosya ne yapılacağını anlatır. `D` numaraları oradaki kararlara işaret eder.

## 1. Akış

1. Pazarlamacı isteğini yazar.
2. **Kural çağrısı:** AI isteği sınıflandırır; kanalları, segment kuralını, teklif bilgisini ve desteklenmeyen koşulları çıkarır.
3. Backend kuralı doğrular ve her kanal için kişi sayısını hesaplar.
4. **İçerik çağrısı:** AI seçili kanalların metnini üretir, metin ekrana akar.
5. Backend metni doğrular. Pazarlamacı elle veya talimatla düzeltir.
6. Pazarlamacı başlatır. Worker'lar gönderir, ekran sayıları canlı gösterir.

## 2. Servisler

| Servis | Görev |
|---|---|
| `web` | React arayüzü. nginx sunar ve `/api` isteklerini iletir. SSE için buffering kapalıdır |
| `api` | HTTP API ve SSE. AI'ı kendisi çağırmaz. Tek kopya çalışır |
| `worker` | River işleri (AI üretimi, alıcı hazırlama, gönderim zinciri, durum olayları, izin değiştirici, temizlik). Birden çok kopya çalışabilir |
| `mock-provider` | Sahte SMS ve email servisi |
| `postgres` | Veri ve River işleri |
| `valkey` | Süren AI üretiminin canlı metni ve provider sonuçlarının kopyası. AOF `everysec` açıktır, verisi volume'da durur, bellek dolunca kayıt silmez (`noeviction`) |
| `otel-lgtm` | İz, metrik, log ve hazır dashboard |

**Teknolojiler:** Go 1.27.4+, Fiber v3, pgx, goose, River, valkey-go, Bifrost; React, TypeScript, Vite, TanStack Router ve Query, shadcn.

`api` ve `worker` aynı Go modülündedir. İkisi de açılırken Postgres kilidi altında migration'ı ve tablo boşsa seed'i çalıştırır.

`.env` içinde `AI_API_KEY` varsa canlı mod, yoksa test modu (mock LLM) çalışır. `GET /api/meta` modu ve modeli döner, key'i asla dönmez; arayüz bunu rozet olarak gösterir. `.env` git'e girmez, `.env.example` girer.

**Düzgün kapanma:** Servis kapanma sinyali alınca hazır olmadığını bildirir. `worker` yeni iş almaz ve süren 100 kişilik işi bitirir; zincirin sonraki işini başka worker alır. Süren AI üretimini de bitirir. Compose bekleme süresi, AI üretiminin 2 dakikalık sınırından uzundur.

### Modüller

Klasör yapısı ve kurallar [CLAUDE.md](../CLAUDE.md) dosyasındadır.

| Modül | Tablolar | `contracts` ile sunduğu |
|---|---|---|
| `audience` | `customers`, `customer_behaviors` | Katalog, kural doğrulama, sayma, ID listesi, son kontrol, izin kapatma |
| `composer` | `ai_calls`, `ai_budget` | Kural üretme, içerik üretme, içerik doğrulama |
| `campaign` | `campaigns` | - (`campaign.launched` olayını yayınlar) |
| `delivery` | `jobs`, `campaign_channels`, `campaign_stats`, `deliveries`, `channel_state` | Sayaç okuma; `delivery.expanded`, `delivery.completed`, `delivery.failed` olayları |

Bağımlılık yönü: `composer` → `audience`; `campaign` → `audience`, `composer`, `delivery`; `delivery` → `audience`. `delivery`, `campaign` modülünü import etmez; başlatma olayının tipi `delivery/contracts` içindedir.

River tabloları `platform` katmanına ait `river` şemasındadır. Her olay, yayınlayan modülün transaction'ında bir River işi olarak yazılır; dinleyen modül işi yürütür. Modüller River'ı doğrudan değil, `platform` içindeki küçük bir interface ile kullanır.

`campaign` durumu, `delivery` olaylarıyla koşullu olarak ilerler; tekrar gelen olay durumu geri almaz.

## 3. Veri modeli

| Tablo | Kolonlar ve kurallar |
|---|---|
| `customers` | `id`, `first_name`, `last_name`, `email`, `phone`, `city`, `birth_date`, `gender`, `registered_at`, `sms_consent`, `email_consent` |
| `customer_behaviors` | `event_id`, `customer_id`, `behavior_type`, `behavior_key`, `value_text`, `value_numeric`, `occurred_at`. PK: `event_id + behavior_key`. Değer kolonlarından tam olarak biri doludur |
| `campaigns` | `id`, `owner_id`, `prompt`, `status`, `version`, `generation_id`, `brief`, `rule`, `unsupported`, `unsupported_ack_at`, `sms_text`, `email_subject`, `email_body`, `launched_at`, `finished_at` |
| `jobs` | `campaign_id` (PK), kural, metin ve kanalların başlatma anındaki kopyası, `launched_at`, `expanded_at`, `finished_at` |
| `campaign_channels` | `campaign_id`, `channel`, `target_count`, `last_served_at` |
| `campaign_stats` | `campaign_id`, `channel`, `status`, `reason`, `count`. PK: ilk dört kolon |
| `deliveries` | `id` (provider'a giden `message_id`), `campaign_id`, `customer_id`, `channel`, `status`, `reason`, `attempts`, `ambiguous_attempts`, `next_attempt_at`, `batch_id`. Unique: `campaign_id + customer_id + channel` |
| `channel_state` | `channel`, `next_send_at`, `paused_until`, `pause_reason`, `consecutive_failures` |
| `ai_calls` | `id`, `campaign_id`, `kind`, `instruction`, `model`, `status` (`queued`, `running`, `succeeded`, `failed`), `runs`, `raw_response`, `error`, token sayıları, `cost_usd`. Bir satır bir üretimdir; otomatik düzeltme ve retry aynı satıra eklenir |
| `ai_budget` | `day`, `reserved_usd`, `spent_usd` |

- Her davranış olayı, özelliklerine ek olarak `behavior_key = 'event'`, `value_numeric = 1` satırı yazar. Özelliksiz koşullar bu satırı sayar.
- `customer_behaviors` index'leri: `(behavior_type, behavior_key, value_text, occurred_at, customer_id)` ve aynı sırayla `value_numeric`. İkisi de yalnızca dolu değerleri kapsar.
- Sıradaki kişileri seçmek için `deliveries` üzerinde yalnızca `pending` satırları kapsayan `(channel, campaign_id, next_attempt_at)` index'i vardır.

### Kampanya durumları

`generating` → `ready` → `queued` → `sending` → `completed`

- `generating` → `rejected`: istek kampanya değildir.
- `generating` → `failed`: AI çağrısı başarısızdır. Pazarlamacı yeniden dener.
- `queued` → `failed`: alıcı hazırlama 5 denemede başarılamadı. Hiç mesaj gitmemiştir, neden ekranda gösterilir.
- `ready` durumunda düzenleme yapılabilir; `queued` ve sonrası değiştirilemez.
- Dakikada bir çalışan kontrol, `queued` veya `running` görünen ama yaşayan River işi kalmamış üretimi `failed` yapar ve kilidi açar. Kampanya hâlâ `generating` ise o da `failed` olur.

### Gönderim durumları

`pending`, `sending`, `unknown`, `sent`, `skipped`, `failed`. Son üçü kesindir ve değişmez.

## 4. Segment kuralı

AI şemaları iç içe (recursive) yapıyı desteklemez. Kural bu yüzden iki seviyelidir: gruplar VE ile, grup içindeki koşullar VEYA ile bağlanır. Her koşul `negate` ile terslenebilir.

```json
{
  "all": [
    {"any": [{"kind": "profile", "field": "city", "op": "eq", "value": "İstanbul", "negate": false}]},
    {"any": [{"kind": "behavior", "type": "cart_add", "within_days": 30, "where": [],
              "metric": "count", "op": "gte", "value": 1, "negate": false}]},
    {"any": [{"kind": "behavior", "type": "purchase", "within_days": 30, "where": [],
              "metric": "count", "op": "eq", "value": 0, "negate": false}]}
  ]
}
```

**Katalog:**
- Profil: `city`, `age`, `gender`, `registered_days_ago`
- Davranış: `cart_add` ve `purchase` (`category`, `brand`, `price`), `visit` (`platform`)
- Metrik: `count`, `sum` (yalnızca sayısal özellik)
- Operatör: `eq`, `neq`, `gt`, `gte`, `lt`, `lte`, `in`

**Doğrulama:**
- Alan, tip, özellik ve operatör katalogda olmalı, değer tipi uymalıdır.
- `within_days` 1-365 arasındadır. En fazla 10 grup ve grup başına 10 koşul olabilir.
- Boş kural reddedilir. Herkese gönderim ancak AI bunu açıkça `everyone: true` ile belirtirse ve ekranda uyarıyla mümkündür.
- Şehir ve kategori değerleri bilinen listeyle karşılaştırılır; bilinmeyen değer desteklenmeyen koşul sayılır.

**SQL:** Kolon adları ve operatörler koddaki sabitlerden, bütün değerler parametreden gelir. Aynı `event_id` satırları `where` koşullarını birlikte sağlamalıdır.

**Zaman:** Pencere başlangıcı kampanyanın başlatıldığı ana göre sabitlenir, bitişi açıktır. Böylece başlatmadan sonraki alışveriş de görülür.

Kural ekranda Türkçe cümle olarak gösterilir. Cümleyi AI değil, backend kuraldan üretir.

## 5. AI

### Çağrılar

| | Kural | İçerik |
|---|---|---|
| Girdi | Kullanıcı isteği ve katalog | Kural çağrısından gelen `brief` ve kanallar. Ham istek gönderilmez |
| Çıktı | `is_campaign`, `rejection_reason`, `channels`, `rule`, `everyone`, `brief`, `unsupported_conditions` | `sms_text`; `email.subject`, `heading`, `paragraphs`, `button_text` |
| Geçersizse | 1 otomatik düzeltme | Hata ekranda gösterilir |

`brief`: teklif, indirim yüzdesi, ton ve amaç. İstekte kanal yoksa iki kanal da seçilir; pazarlamacı ekrandan değiştirebilir.

### Çıktı kontrolü

1. Bitiş nedeni: kesilmiş, reddedilmiş veya `schema_enforcement_failed` yanıt kullanılmaz.
2. JSON, Go tiplerine bilinmeyen alan kabul edilmeden çevrilir.
3. İçerik kuralları:
   - SMS ret metni dahil en fazla 160 (yazılabilen kısım 147), konu en fazla 80 karakter (Unicode karakter sayısı).
   - Ret metnini backend ekler; önizleme onu da gösterir.
   - SMS ve konuda değişken yoktur. Email gövdesinde yalnızca `{{first_name}}` ve `{{last_name}}` geçerlidir.
   - Metindeki indirim yüzdesi `brief` ile aynıdır.
   - İzinli domain'ler dışında link yoktur. Email butonunun adresi ayardan gelir.

`{{first_name}}` değeri boşsa "Değerli Müşterimiz" yazılır. Mesajda işlenmemiş `{{...}}` kalırsa o mesaj gönderilmez, `failed` olur.

Elle düzenleme de 3. maddeden geçer. Elle değiştirilen indirim yüzdesi engel değil, uyarıdır.

### Talimatla düzeltme

- Kitle talimatı kural çağrısını mevcut kuralla birlikte yeniden çalıştırır. İçerik talimatı yalnızca ilgili kanalın metnini, `brief`'i ve talimatı yollar.
- Talimat, ilk istekle aynı güvenlik düzeyindedir: uzunluğu sınırlıdır, çıktısı aynı kontrollerden geçer.
- Başarısız talimat kampanyayı bozmaz; önceki kural ve metin kalır.
- Kampanyada aynı anda tek üretim çalışır (Tekrarlanan istekler).
- Desteklenmeyen koşul varsa içerik çağrısı pazarlamacının onayından sonra yapılır.
- Kitle 0 olduğu için içerik üretilmediyse, kitle düzeltilip sayı 0'dan büyük olunca içerik üretilir.
- Kitle 0 iken veya günlük tavan dolunca ekranda nedeni yazılır.

### Maliyet ve retry

- Çağrıdan önce en yüksek olası maliyet `ai_budget` içinde tek bir koşullu `UPDATE` ile ayrılır. Yer yoksa çağrı yapılmaz. Sonuçta gerçek maliyet yazılır.
- Fiyatı bilinmeyen model ile uygulama açılmaz; bedava sayılmaz.
- Yarıda kesilen çağrının gerçek maliyeti bilinmediği için ayrılan tutar harcanmış sayılır.
- Bifrost retry'ı kapalıdır. 429 ve 5xx için 1 kez tekrar edilir, `Retry-After` uygulanır. Timeout ve ekrana metin akmaya başladıktan sonraki hatalar tekrar edilmez.
- İstek limiti: kimlik başına dakikada 10, IP başına dakikada 30. IP yalnızca kendi nginx'imizin başlığından okunur.

### Tekrarlanan istekler

AI çağrısı başlatabilen istekler `Idempotency-Key` başlığında UUIDv7 taşır. Kampanya oluştururken bu değer `campaigns.id`, diğerlerinde `ai_calls.id` olur. İsteğin kendi açmadığı ek üretimlerin ID'sini backend üretir.

1. **Key kontrolü `version`'dan önce yapılır.** Satır varsa ve aynı kimliğe aitse: üretim sürüyorsa 409 `generation_in_progress`, bittiyse kayıtlı sonuç döner. Satır başka kimliğe aitse 409 `invalid_key` döner, başka bilgi verilmez.
2. **Kilit:** Tek transaction'da `UPDATE campaigns SET generation_id = key` yalnızca `status = 'ready'`, `version` uyuyor ve kilit boşsa çalışır; ardından `ai_calls` satırı ve `ai.generate` River işi yazılır. Yeni kampanya kilitli oluşur. Hiç satır değişmezse iş eklenmez, 409 döner.
3. **Sonuç** yalnızca `generation_id` hâlâ bu üretime aitse yazılır, `version` artar ve kilit açılır. Başarısız üretim de kilidi açar.
4. **Tekrar dene:** Tek transaction'da `failed` olan satır `queued` yapılır, `runs` sıfırlanır, kilit alınır ve yeni River işi yazılır. Sorun yanıtın kendisindeyse `raw_response` silinir. Satır değişmezse 409 döner.
5. Elle düzenleme, kanal değiştirme ve başlatma, kilit doluyken 409 alır. Koşul, `campaigns` satırını değiştiren `UPDATE` içindedir.

Ekran key'i niyet başına üretir. Bağlantı hatasında aynı key ile tekrar dener. Kullanıcı yeni bir talimat verirse, metni öncekiyle aynı olsa bile yeni key üretir.

### Üretim işi ve akış

`ai.generate` işi ayrı bir River kuyruğundadır. İşin içinde yalnızca üretim ID'si bulunur. Zaman aşımı 2 dakikadır.

1. **Kayıtlı yanıt:** `raw_response` doluysa 5. adıma geçilir. Boşsa ve Valkey'de bu üretimin `done` kaydı varsa oradaki yanıt Postgres'e yazılır ve 5. adıma geçilir.
2. **Çağrı hakkı:** Koşullu `UPDATE` ile `runs` artırılır. 2'yi aşacaksa üretim `failed` olur. Bu sayı River'ın deneme sayısından bağımsızdır.
3. **Akış:** AI çağrılır. Gelen JSON'dan ayıklanan metin parçaları `gen:{id}:{run}` Valkey Stream'ine yazılır. Yanıt tamamlanınca ham hali `done` kaydı olarak eklenir. Stream 1 saat sonra silinir.
4. **Ham yanıt** doğrulanmadan önce Postgres'e yazılır.
5. **Sonuç** doğrulanır. Kampanya, üretim satırı ve kilit tek transaction'da güncellenir. İçerik üretimi gerekiyorsa sonraki `ai.generate` işi aynı transaction'da eklenir ve kilit korunur.

Sonuç yalnızca `generation_id` ve `runs` hâlâ bu çalıştırmaya aitse yazılır; takılıp sonradan uyanan iş bir şey değiştirmez. AI'ın döndürdüğü hatalar River tekrarı başlatmaz, işin içinde ele alınır.

**Ekran:** `api` stream'i okuyup SSE ile iletir. SSE olay kimliği, çalıştırma numarası ile Valkey kayıt ID'sidir; tarayıcı kopunca `Last-Event-ID` ile kaldığı yerden devam eder. AI yeniden çağrılırsa ekrana önceki taslağı temizleyen bir olay gider. `api` ayrıca üretimin durumunu saniyede bir Postgres'ten okur; bitişi ve son metni oradan alır.

**Valkey kapalıysa** yazma ve okuma hataları loglanır, üretim sürer ve sonuç bitince Postgres'ten gösterilir.

## 6. Gönderim

### Başlatma

Önce kampanya okunur ve kontroller bellekte yapılır (optimistic concurrency). Sonra tek transaction: `UPDATE campaigns SET status = 'queued', version = version + 1 ... WHERE id, owner_id, status = 'ready', version uyuyor ve üretim kilidi boşsa`, ardından `campaign.launched` River işi. Hiç satır değişmezse iş eklenmez ve 409 döner. Başlatma öncesinde içerik geçerli, desteklenmeyen koşullar onaylı ve sayı 0'dan büyük olmalıdır.

### Hazırlama

1. River işi bir worker'a verir. Aynı kampanya için ikinci bir iş açılmaz.
2. Worker, işteki kural, metin ve kanalları `delivery.jobs` tablosuna kopyalar.
3. Her kanal için `audience` modülünden kurala uyan ve izni olan kişilerin ID'lerini 5.000'erlik sayfalarla alır, `ON CONFLICT DO NOTHING` ile `deliveries` tablosuna yazar.
4. Son sayfadan sonra tek transaction'da `target_count`, `pending` sayacı, `expanded_at` `delivery.expanded` işi ve kanalın gönderim işi yazılır. Gönderim ancak bundan sonra başlar.
5. `expanded_at` doluysa iş tekrar yapılmaz. Yarıda kalırsa baştan çalışması zararsızdır.
6. İş zaman aşımı 5 dakika, deneme sayısı 5'tir; çöken iş en geç 6 dakikada yeniden başlar. Hakkı biten işin kampanyasını dakikada bir çalışan kontrol `failed` yapar; böylece son denemede çöken worker kampanyayı askıda bırakmaz.

### Gönderim zinciri

Her kanalın kendi River kuyruğu ve aynı anda en fazla bir gönderim işi vardır. Bunu River'ın kanal bazlı unique işi sağlar. Bir iş şu adımları izler:

1. **Durum:** Kanal duraklatıldıysa sonraki işi `paused_until` anına açar ve biter.
2. **Yarım kalanlar:** Kanalda `sending` kalmış satır varsa önceki iş yarıda kesilmiştir. Satırların `batch_id` değeriyle Valkey'deki sonuç kopyasına bakılır; kopya varsa sonuçlar 7. adımdaki gibi yazılır. Kopyası olmayanlar `unknown` olur. Zamanı gelen `unknown` satırlar provider'a sorulur.
3. **Seçim:** Bekleyeni olan kampanyalar `campaign_stats` tablosundan bulunur. Zamanı gelmiş 100 satır bu kampanyalardan eşit pay alınarak seçilir. Payını dolduramayan kampanyanın yeri diğerlerine verilir. Kampanya sayısı 100'ü aşarsa `last_served_at` değeri en eski olanlar önce gelir.
4. **Sıra:** `channel_state.next_send_at` tek `UPDATE` ile 1,05 saniye ileri alınır. Kalan bekleme DB saatine göre döner, worker yerel monotonik saatle bekler.
5. **Son kontrol:** `audience` modülü 100 ID için izni ve kuralı tek sorguda kontrol eder, uygun olanların adres ve adını döner. Uymayanlar `skipped`, kalanlar yeni bir `batch_id` ile `sending` olur. Bu, göndermeden önce toplu olarak kaydedilir.
6. **Çağrı:** Worker sırasına 50 ms'den fazla geç kaldıysa göndermez, satırları `pending` yapar ve yeni sıra alır. Zaman aşımı 10 saniyedir.
7. **Yazma:** Tek transaction'da ve toplu `UPDATE` ile sonuçlar, kampanyaya göre gruplanmış sayaçlar, sonraki gönderim işi ve bu işin tamamlandığı yazılır. Sonuç yalnızca satır hâlâ `sending` ve `batch_id` aynıysa yazılır; sayaçlar gerçekten değişen satır kadar artar. DB hatasında 5 kez artan beklemeyle denenir.

   **Sonuç kopyası:** Provider yanıtı gelir gelmez ayrı bir goroutine bütün batch'in sonucunu tek komutla `send:{batch_id}` anahtarına yazar. Süre sınırı 100 ms, saklama süresi 24 saattir. İçinde yalnızca `message_id` ve sonuç kodları bulunur. Hata loglanır ve sayılır, gönderim beklemez. Düzgün kapanmada goroutine'in bitmesi beklenir.

Gönderilecek kimse yoksa sonraki iş en yakın `next_attempt_at` anına açılır. Bekleyen hiç kalmadıysa zincir biter. 5 saniyede bir çalışan periyodik iş, bekleyeni olan ama işi olmayan kanalın zincirini yeniden başlatır.

Gönderim işinin zaman aşımı 30 saniye, kurtarma süresi 60 saniyedir. İş hata alırsa River onu yeniden başlatır; 2. adım çift gönderimi önler.

### Hata sınıfları

D21'deki tabloya ek olarak:
- 500 ve 502 yanıtları belirsiz sayılır, çünkü istek provider'a ulaşmıştır.
- Bekleme: `min(2^deneme saniye, 60)` ve tam jitter. 5 denemeden sonra `failed`.
- `Retry-After` yoksa veya okunamıyorsa kanal 5 saniye durur. Yeni süre öncekini kısaltamaz.
- Art arda 5 kanal hatasında kanal 30 saniye durur, sonra tek batch ile denenir.
- 401 ve 403'te kanal `auth` nedeniyle durur, dakikada bir denenir ve ekranda gösterilir.

### Belirsiz sonuç

1. Timeout alan veya `sending` durumunda kalıp Valkey'de sonuç kopyası bulunmayan satır `unknown` olur. Valkey kapalıysa kopya yok sayılır.
2. En az 10 saniye sonra provider'a `message_id` ile sorulur, bulunamazsa 10 saniye sonra bir kez daha.
3. Bulunursa provider'ın sonucu yazılır. Sorgunun kendisi hata alırsa "bulunamadı" sayılmaz, beklenip yeniden sorulur.
4. Bulunamazsa satır `pending` olur ve izin kontrolü dahil zincire yeniden girer. İki tekrardan sonra hâlâ belirsizse `failed`, neden `unknown_outcome`.

`pending` satır hiç gönderilmemiştir ve doğrudan seçilebilir. `sent` satır bir daha seçilmez.

### Bitiş ve temizlik

`expanded_at` dolu ve kesinleşmemiş satır yoksa sonuçlarla aynı transaction'da `delivery.completed` işi yazılır ve kampanya `completed` olur. `deliveries` satırları bitişten 7 gün sonra silinir, sayaçlar kalır.

## 7. Canlı takip

- `api`, ekranı açık olan her kampanyanın sayılarını `campaign_stats` tablosundan saniyede bir okur ve değiştiyse SSE ile yollar.
- Aynı kampanyayı izleyen bütün sekmeler tek okumayı paylaşır. İzleyen yoksa okuma yapılmaz.
- Ekran: hedef, gönderilen, bekleyen, atlanan ve başarısız sayıları; nedenler; kanalın duraklama nedeni ve bitiş anı.

## 8. HTTP API

| Yöntem | Yol | İş |
|---|---|---|
| POST | `/api/campaigns` | İstekten kampanya oluşturur |
| GET | `/api/meta` | Çalışma modu ve model |
| GET | `/api/campaigns`, `/api/campaigns/:id` | Yalnızca kendi kampanyaları |
| GET | `/api/campaigns/:id/events` | SSE |
| POST | `/api/campaigns/:id/audience/revise` | Kitleyi talimatla değiştirir |
| POST | `/api/campaigns/:id/content/:channel/revise` | Metni talimatla değiştirir |
| POST | `/api/campaigns/:id/generations/:generationId/retry` | Başarısız üretimi yeniden kuyruğa koyar |
| PATCH | `/api/campaigns/:id/content/:channel` | Elle düzenler |
| PATCH | `/api/campaigns/:id/channels` | Kanalları değiştirir |
| POST | `/api/campaigns/:id/acknowledge-unsupported` | Desteklenmeyen koşulları onaylar |
| POST | `/api/campaigns/:id/launch` | Başlatır |

- Kampanya oluşturma, iki `revise` ve `acknowledge-unsupported` AI çağrısı başlatabildiği için `Idempotency-Key` ister (§5).
- Var olan kampanyayı değiştiren her istek `version` taşır, eskiyse 409 döner.
- Kitle değişirse desteklenmeyen koşul onayı sıfırlanır.
- Başkasının kampanyası 404 döner.
- Cookie `HttpOnly` ve `SameSite=Strict`; değiştiren isteklerde `Origin` kontrol edilir.
- `/livez`, `/readyz` ve `/metrics` web adresinden değil, servislerin kendi yerel portlarından açılır. Adresler README'de yazar.

## 9. Mock provider

| Yol | Davranış |
|---|---|
| `POST /v1/{channel}/messages` | En fazla 100 mesaj alır, mesaj başına sonuç döner |
| `POST /v1/{channel}/messages/lookup` | `message_id` listesiyle sonuç döner |
| `POST /admin/scenario` | Testler için sıradaki yanıtları belirler |
| `GET /admin/received` | Gerçekten "teslim edilen" mesajları verir |

- Kanal başına kayan 1 saniyelik pencerede 100 mesaj sınırını kendisi uygular.
- Rastgele hata, gecikme ve 429 oranları ayardan gelir. `Retry-After` sırayla saniye ve HTTP tarihi olarak döner.
- "Kabul et ama yanıt verme" durumunu üretir.
- Kişi hataları: geçersiz adres, geçici hata, alıcı reddi.
- `DEDUPE_ENABLED` ve `LOOKUP_ENABLED` varsayılan açıktır.
- `/admin` yalnızca iç ağdan erişilir.

## 10. Seed

- 10.000 müşteri, sabit rastgelelik anahtarı, kurulum anına göre tarihler.
- D25'teki kitleler tam sayıyla üretilir; örnek prompt'lar arayüzde tıklanabilir.
- Pencereli kurallar için olaylar pencere sınırından en az 7 gün uzağa yerleştirilir; kitleler kurulumdan sonraki hafta boyunca değişmez.
- İzin değiştirici varsayılan olarak 5 saniyede 10 rastgele müşterinin iznini tersine çevirir ve 2 dakika sonra eski haline döndürür. Aynı anda en fazla yaklaşık 240 müşteri değişiktir. Geri dönüş bilgisi DB'de tutulur. Ayarla kapanır. River'ın periyodik işi olduğu için birden çok worker'da tek kopya çalışır.

## 11. Gözlemlenebilirlik

- İz: istek → River işi → AI çağrısı; başlatma → River işi → hazırlama → batch → provider. River işi iz bilgisini taşır.
- Metrikler: kanal ve nedene göre gönderim, retry, 429, belirsiz sonuç, kurtarılan iş, yeniden başlatılan zincir, bekleyen satır, en eski bekleyen River işinin yaşı, provider süresi, AI çağrısı, token ve maliyet, çökme sonrası yeniden çağrılan veya kayıtlı yanıttan kurtarılan üretim, Valkey hatası, sonuç kopyasından kurtarılan gönderim.
- Loglara prompt, telefon ve email yazılmaz.

## 12. Testler

- `make test`: birim ve entegrasyon testleri. Docker ve Go gerekir, API key gerekmez. Container'lar sonunda silinir.
- `make eval`: gerçek LLM, yaklaşık 40 örnek. API key ister, başlamadan tahmini maliyeti yazar.

DECISIONS.md D28'deki durumlara ek olarak kanıtlanacaklar:
- Eşzamanlı iki başlatma isteğinden yalnızca biri başarılı olur.
- Eşzamanlı AI istekleri günlük tavanı aşamaz.
- Kural değerindeki SQL parçası parametre olarak kalır.
- Hazırlama yarıda kesilip tekrarlanınca kimse eksik kalmaz.
- Sayaçların toplamı her zaman `deliveries` satır sayısına eşittir.

## 13. Bilinçli olarak yapılmayanlar

Kampanyayı durdurma ve zamanlama, kampanyalar arası tekrar kontrolü, birden çok `api` kopyası, teslim raporu (provider'ın kabulü `sent` sayılır), kullanıcı grubu başına template, HTTPS sonlandırma.
