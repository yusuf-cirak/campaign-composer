# Smart Campaign Composer: Spec

Status: ready-for-agent

Kararlar [DECISIONS.md](../DECISIONS.md) dosyasında, elenen seçenekler [adr/](adr/) altındadır. Bu dosya ne yapılacağını anlatır. `D` numaraları oradaki kararlara işaret eder.

## 1. Akış

1. Pazarlamacı isteğini yazar.
2. **Kural çağrısı:** AI isteği sınıflandırır; kanalları, segment kuralını, teklif bilgisini ve desteklenmeyen koşulları çıkarır.
3. Backend kuralı doğrular ve her kanal için kişi sayısını hesaplar.
4. **İçerik çağrısı:** AI seçili kanalların metnini üretir, metin ekrana akar.
5. Backend metni doğrular. Pazarlamacı elle veya talimatla düzeltir.
6. Pazarlamacı başlatır. Worker'lar gönderir, provider sonuçları webhook ile bildirir, ekran sayıları canlı gösterir.

## 2. Servisler

| Servis | Görev |
|---|---|
| `web` | React arayüzü. nginx sunar ve `/api` isteklerini iletir. SSE için buffering kapalıdır |
| `api` | HTTP API, SSE ve provider webhook'u. AI'ı kendisi çağırmaz. Tek kopya çalışır |
| `worker` | River işleri (AI üretimi, alıcı hazırlama, gönderim zinciri, webhook olayları, kontrol işi, izin değiştirici, temizlik). Birden çok kopya çalışabilir |
| `mock-provider` | Sahte SMS ve email servisi |
| `postgres` | Veri ve River işleri |
| `valkey` | Süren AI üretiminin canlı metni ve provider'ın kabul kayıtları. AOF `everysec` açıktır, verisi volume'da durur, bellek dolunca kayıt silmez (`noeviction`) |
| `otel-lgtm` | İz, metrik, log ve hazır dashboard |

**Teknolojiler:** Go 1.27.4+, Fiber v3, pgx, goose, River, valkey-go, Bifrost; React, TypeScript, Vite, TanStack Router ve Query, shadcn (Base UI), Zod; testte Vitest, Playwright, MSW (D53).

`api` ve `worker` aynı Go modülündedir. İkisi de açılırken Postgres kilidi altında migration'ı ve tablo boşsa seed'i çalıştırır.

`.env` içinde `AI_API_KEY` varsa canlı mod, yoksa test modu (mock LLM) çalışır. `GET /api/meta` modu, modeli ve örnekleri döner, key'i asla dönmez; arayüz modu rozet olarak gösterir. `.env` git'e girmez, `.env.example` girer.

**Düzgün kapanma:** Servis kapanma sinyali alınca hazır olmadığını bildirir. `worker` yeni iş almaz ve süren 100 kişilik işi bitirir; zincirin sonraki işini başka worker alır. Süren AI üretimini de bitirir. Compose bekleme süresi, AI üretiminin 2 dakikalık sınırından uzundur.

### Sorumluluk alanları

Kod düzeni [design/backend.md](design/backend.md) dosyasındadır (D38). Aşağıdaki tablo klasörleri değil, hangi işin nereye ait olduğunu gösterir.

| Alan | Tablolar | Sorumluluğu |
|---|---|---|
| `audience` | `customers`, `customer_behaviors`, `address_blocks` | Katalog, kural doğrulama, sayma, ID listesi, son kontrol, izin ve adres kapatma |
| `composer` | `ai_calls`, `ai_budget` | Kural üretme, içerik üretme, içerik doğrulama |
| `campaign` | `campaigns` | Kampanya durumu, düzenleme, başlatma |
| `delivery` | `campaign_channels`, `campaign_stats`, `deliveries`, `channel_state`, `webhook_events` | Hazırlama, gönderim, webhook, kontrol işi, durdurma, sayaçlar |

River tabloları ayrı `river` şemasındadır.

Kampanyanın durumu, onu değiştiren transaction'da koşullu olarak yazılır; ayrı durum olayı yoktur (D54).

## 3. Veri modeli

| Tablo | Kolonlar ve kurallar |
|---|---|
| `customers` | `id`, `first_name`, `last_name`, `email`, `phone`, `city`, `birth_date`, `gender`, `registered_at`, `sms_consent`, `email_consent` |
| `customer_behaviors` | `event_id`, `customer_id`, `behavior_type`, `behavior_key`, `value_text`, `value_numeric`, `occurred_at`. PK: `event_id + behavior_key`. Değer kolonlarından tam olarak biri doludur |
| `campaigns` | `id`, `owner_id`, `prompt`, `status`, `version`, `generation_id`, `brief`, `rule`, `unsupported`, `unsupported_ack_at`, `include_blocked`, `channels`, `recipient_counts`, `rejection_reason`, `failure_stage` (`rule`, `expansion`), `failure_code`, `sms_text`, `email_content`, `unique_recipient_count`, `created_at`, `launched_at`, `expanded_at`, `finished_at` |
| `address_blocks` | `id`, `customer_id`, `channel`, `address_hash`, `reason`, `provider_code`, `campaign_id`, `created_at`, `blocked_at`, `lifted_at`. Unique: `campaign_id + customer_id + channel` |
| `campaign_channels` | `campaign_id`, `channel`, `status`, `target_count`, `last_served_at`, `pause_reason`, `accepted_reason`, `paused_at`, `expires_at`, `finished_at` |
| `campaign_stats` | `campaign_id`, `channel`, `status`, `reason`, `count`. PK: ilk dört kolon |
| `deliveries` | `id`, `campaign_id`, `customer_id`, `channel`, `status`, `reason`, `attempts`, `ambiguous_attempts`, `next_attempt_at`, `batch_id`, `provider_sent_at`, `next_check_at`. Unique: `campaign_id + customer_id + channel` |
| `webhook_events` | `event_id` (PK), `delivery_id`, `batch_id`, `status`, `error_code`, `occurred_at`, `received_at`, `processed_at`. Telefon, email ve ham gövde saklanmaz |
| `channel_state` | `channel`, `next_send_at`, `turn_no`, `paused_until`, `pause_reason`, `consecutive_failures` |
| `ai_calls` | `id`, `campaign_id`, `kind`, `instruction`, `model`, `status` (`queued`, `running`, `succeeded`, `failed`), `runs`, `raw_response`, `error`, token sayıları, `cost_usd`. Bir satır bir üretimdir; otomatik düzeltme ve retry aynı satıra eklenir |
| `ai_budget` | `day`, `reserved_usd`, `spent_usd` |

- `campaigns.channels` seçili kanalları tutar; kapatılan kanalın metni silinmez. `email_content` konu, başlık, paragraflar ve buton yazısını ayrı alanlar olarak saklar (D30).
- Birlikte dolan kolonlar `CHECK` ile korunur: durdurma alanları yalnızca `paused` kanalda, `failure_stage` ve `failure_code` yalnızca `failed` kampanyada doludur.
- `campaigns.recipient_counts`, hazırlıkta gösterilen sayılardır: kanal başına kişi, nedene göre kapalı adres ve farklı kişi. Kural, kanal veya `include_blocked` değişince aynı transaction'da yeniden hesaplanır; canlı yayın kitle sorgusu çalıştırmaz. Başlatma sayıyı yeniden hesaplar, kesin hedefi alıcı hazırlama belirler.
- Her davranış olayı, özelliklerine ek olarak `behavior_key = 'event'`, `value_numeric = 1` satırı yazar. Özelliksiz koşullar bu satırı sayar.
- `customer_behaviors` index'leri: `(behavior_type, behavior_key, value_text, occurred_at, customer_id)` ve aynı sırayla `value_numeric`. İkisi de yalnızca dolu değerleri kapsar.
- Sıradaki kişileri seçmek için `deliveries` üzerinde yalnızca `pending` satırları kapsayan `(channel, campaign_id, next_attempt_at)` index'i vardır. `batch_id` ve sonuç bekleyenlerin `next_check_at` kolonu da index'lidir.
- `address_blocks`: `blocked_at` dolu, `lifted_at` boş ve `address_hash` müşterinin şimdiki adresiyle aynıysa adres kapalıdır. `blocked_at` boş satır, 30005 için sayılan ilk hatadır.

### Kampanya durumları

`generating` → `ready` → `queued` → `sending` → `completed`

- `generating` → `rejected`: istek kampanya değildir.
- `generating` yalnızca ilk kural çağrısını kapsar. Kural geçerliyse kampanya `ready` olur; metinler o anda henüz olmayabilir ve içerik üretimi kilidi tutarak sürer.
- `generating` → `failed`: ilk kural çağrısı başarısızdır. **Tekrar dene** kampanyayı yeniden `generating` yapar.
- İçerik üretimi başarısız olursa kampanya `ready` kalır; hata yalnızca ilgili metin kartlarında görünür (D48).
- `queued` → `failed`: alıcı hazırlama 5 denemede başarılamadı. Hiç mesaj gitmemiştir, neden ekranda gösterilir. Kesindir, **Tekrar dene** çalışmaz; pazarlamacı aynı istekle yeni kampanya açar.
- `ready` durumunda düzenleme yapılabilir; `queued` ve sonrası değiştirilemez. Bütün hazırlık değişiklikleri `status = 'ready'` koşulunu taşıyan tek kayıt metodundan geçer.
- Dakikada bir çalışan üretim kontrolü, `queued` veya `running` görünen ama yaşayan River işi kalmamış üretimi `failed` yapar ve kilidi açar. Kampanya hâlâ `generating` ise o da `failed` olur.

### Kampanya kanalı durumları

| Durum | Anlamı |
|---|---|
| `sending` | Kanal tur alır |
| `paused` | Tur almaz, pazarlamacının kararını bekler |
| `finishing` | Bitirildi, kalan satırlar `skipped` yapılıyor |
| `completed` | Gönderilecek veya tekrar denenebilecek kimse yok |

### Gönderim durumları

| Durum | Anlamı | Kesin mi |
|---|---|---|
| `pending` | Gönderilmeyi veya tekrar denenmeyi bekliyor | Hayır |
| `sending` | İstek yolda, belki gitti | Hayır |
| `unknown` | İstek yanıtsız kaldı, provider'a sorulacak | Hayır |
| `provider_sent` | Provider kabul etti, sonuç bekleniyor | Hayır |
| `delivered` | Teslim edildi | Evet |
| `failed` | Gitmedi, tekrar denenmeyecek | Evet |
| `skipped` | İzin, kural veya bitirme nedeniyle gönderilmedi | Evet |
| `unconfirmed` | Sonuç hiç gelmedi, tekrar gönderilmez | Yalnızca geç gelen sonuçla `delivered`, `failed` veya `skipped` olur |

Tekrar bekleyen kişi `pending` durumunda, `reason = 'retry'` ile durur; sayaçta ilk gönderimlerden bu şekilde ayrılır.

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

**Kapalı adresler:** Sayım, hazırlama ve son kontrol, o kanalda adresi kapalı müşterileri dışarıda bırakır. `include_blocked` açıksa dahil edilirler. Ekran, dışarıda kalanları nedene göre sayar.

**Farklı kişi:** Kanal sayılarını hesaplayan sorgu, seçili kanalların en az birinde sayılan farklı müşterileri de döner (`unique_recipient_count`). Ekran bu sayıyı kendisi hesaplamaz.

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

`{{first_name}}` değeri boşsa "Değerli Müşterimiz" yazılır. Mesajda işlenmemiş `{{...}}` kalırsa o mesaj gönderilmez, `failed` olur (neden `unresolved_variable`).

Elle düzenleme de 3. maddeden geçer. Kurala uymayan metin saklanır ve gösterilir, ama başlatılamaz. `brief`'ten farklı indirim yüzdesi, metni kim yazarsa yazsın engel değil, uyarıdır. Sorunlar saklanmaz, her okumada hesaplanır.

### Talimatla düzeltme

- Kitle talimatı kural çağrısını mevcut kuralla birlikte yeniden çalıştırır. İçerik talimatı yalnızca ilgili kanalın metnini, `brief`'i ve talimatı yollar.
- Talimat, ilk istekle aynı güvenlik düzeyindedir: uzunluğu sınırlıdır, çıktısı aynı kontrollerden geçer.
- Başarısız talimat kampanyayı bozmaz; önceki kural ve metin kalır.
- Kampanyada aynı anda tek üretim çalışır (Tekrarlanan istekler).
- Desteklenmeyen koşul varsa içerik çağrısı pazarlamacının onayından sonra yapılır.
- Kitle 0 olduğu için içerik üretilmediyse, kitle talimatı sayıyı 0'dan büyük yapınca içerik üretilir.
- İçerik yalnızca kişi sayısı 0'dan büyük olan seçili kanallar için üretilir.
- Kanal ve kapalı adres anahtarları AI çağrısı başlatmaz. Metin eksik kalırsa pazarlamacı **Metni üret** ile `content/generate` isteğini yollar; tek çağrı bütün eksik metinleri üretir. Var olan metin değişmez, kapatılan kanalın metni silinmez.
- Kitle 0 iken veya günlük tavan dolunca ekranda nedeni yazılır.

### Test modu

- Go kodundaki tek liste, örnek istekleri (kısa başlık ve tam metin) ve kitle, SMS, email kartlarının ikişer örnek talimatını tutar. Mock LLM, testler ve `GET /api/meta` bu listeyi kullanır.
- Kitle örnek talimatı mevcut kurala koşul ekler; koşul zaten varsa kural değişmez. Sayı gerçek SQL ile yenilenir. SMS ve email örnek talimatı, o örnek kampanyanın hazır ikinci metnini döner.
- Örneklerle birebir eşleşmeyen metin (baştaki ve sondaki boşluk önemsizdir) 422 `test_mode_example_only` alır. Kontrol, var olan key kontrolünden sonra ve satır açılmadan önce yapılır; kampanya, üretim satırı ve River işi oluşmaz.
- Örnekten oluşmamış bir kampanyada, örneğin canlı modda açılıp key kaldırıldıysa, AI çağrısı gerektiren her istek aynı yanıtı alır.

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
4. **Tekrar dene:** Tek transaction'da `failed` olan satır `queued` yapılır, `runs` sıfırlanır, kilit alınır ve yeni River işi yazılır. Sorun yanıtın kendisindeyse `raw_response` silinir. Yalnızca kampanya `ready` ise veya `failure_stage = 'rule'` ile `failed` ise çalışır. Satır değişmezse 409 döner.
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

**Ekran:** `api` stream'i okuyup SSE ile iletir (§8, SSE olayları). `api` ayrıca üretimin durumunu saniyede bir Postgres'ten okur; bitişi ve son metni oradan alır.

**Valkey kapalıysa** yazma ve okuma hataları loglanır, üretim sürer ve sonuç bitince Postgres'ten gösterilir.

## 6. Gönderim

### Başlatma

Önce kampanya okunur ve kontroller bellekte yapılır (optimistic concurrency). Sonra tek transaction: `UPDATE campaigns SET status = 'queued', version = version + 1 ... WHERE id, owner_id, status = 'ready', version uyuyor ve üretim kilidi boşsa`, ardından alıcı hazırlama işi. Hiç satır değişmezse iş eklenmez ve 409 döner. Başlatma öncesinde içerik geçerli, desteklenmeyen koşullar onaylı ve seçili her kanalın sayısı 0'dan büyük olmalıdır.

### Hazırlama

1. River işi bir worker'a verir. Aynı kampanya için ikinci bir iş açılmaz.
2. Worker kuralı ve kanalları `campaigns` satırından okur; satır artık değişmez.
3. Her kanal için kurala uyan, izni olan ve adresi açık kişilerin ID'lerini 5.000'erlik sayfalarla alır, `ON CONFLICT DO NOTHING` ile `deliveries` tablosuna yazar.
4. Son sayfadan sonra tek transaction'da `campaign_channels` satırı (`sending`, `expires_at` başlatmadan 24 saat sonra), `target_count`, `pending` sayacı, `campaigns.unique_recipient_count` (yazılan `deliveries` satırlarındaki farklı müşteri sayısı), `expanded_at`, kampanyanın `sending` durumu ve kanalın gönderim işi yazılır. Gönderim ancak bundan sonra başlar.
5. `expanded_at` doluysa iş tekrar yapılmaz. Yarıda kalırsa baştan çalışması zararsızdır.
6. İş zaman aşımı 5 dakika, deneme sayısı 5'tir; çöken iş en geç 6 dakikada yeniden başlar. Hakkı biten işin kampanyasını dakikada bir çalışan kontrol `failed` (`failure_stage = 'expansion'`) yapar; böylece son denemede çöken worker kampanyayı askıda bırakmaz.

### Gönderim zinciri

Her kanalın kendi River kuyruğu ve aynı anda en fazla bir gönderim işi vardır. Bunu River'ın kanal bazlı unique işi sağlar. Bir iş, yani bir tur, şu adımları izler:

1. **Durum:** Kanal beklemedeyse sonraki işi `paused_until` anına açar ve biter.
2. **Yarım kalanlar:** Kanalda `sending` kalmış satır varsa önceki iş yarıda kesilmiştir. `batch_id` ile Valkey'deki kabul kaydına bakılır; kayıt varsa satırlar `provider_sent` olur, yoksa `unknown` olur. Zamanı gelen `unknown` satırlar provider'a sorulur.
3. **Kampanya seçimi:** `campaign_channels.status = 'sending'` olan ve zamanı gelmiş bekleyeni bulunan kampanyalardan `last_served_at` değeri en eski olan seçilir. Yalnızca tekrarı kalan kampanyalar, ilk gönderim bekleyen kampanya varken `turn_no` değerinin 10'a bölündüğü turlarda seçilebilir.
4. **Kişi seçimi:** O kampanyadan 90 ilk gönderim ve zamanı gelmiş 10 tekrar alınır. Dolmayan yeri diğer taraf kullanır, toplam 100'ü geçmez.
5. **Sıra:** `channel_state.next_send_at` tek `UPDATE` ile 1,05 saniye ileri alınır. Kalan bekleme DB saatine göre döner, worker yerel monotonik saatle bekler.
6. **Son kontrol:** Kampanya kanalının hâlâ `sending` olduğu, izin, adres ve kural tek sorguda kontrol edilir; uygun olanların adresi ve adı alınır. Uymayanlar `skipped`, kalanlar yeni bir `batch_id` ile `sending` olur. Bu, göndermeden önce toplu olarak kaydedilir.
7. **Çağrı:** Worker sırasına 50 ms'den fazla geç kaldıysa göndermez, satırları `pending` yapar ve yeni sıra alır. İstek tek içerik, kişi başına değişkenler ve iki etiket taşır: `delivery_id` ve `batch_id`. Zaman aşımı 10 saniyedir.
8. **Yazma:** 202 gelirse tek transaction'da satırlar `provider_sent` olur; sayaçlar, sonraki gönderim işi ve bu işin tamamlandığı yazılır. Satır yalnızca hâlâ `sending` ve `batch_id` aynıysa değişir; webhook daha önce geldiyse onun yazdığı sonuç korunur. DB hatasında 5 kez artan beklemeyle denenir.

   **Kabul kaydı:** Yanıt gelir gelmez ayrı bir goroutine `operationId` değerini tek komutla `send:{batch_id}` anahtarına yazar. Süre sınırı 100 ms, saklama süresi 24 saattir. Hata loglanır ve sayılır, gönderim beklemez. Düzgün kapanmada goroutine'in bitmesi beklenir.

Gönderilecek kimse yoksa sonraki iş en yakın `next_attempt_at` anına açılır. Bekleyen hiç kalmadıysa zincir biter. 5 saniyede bir çalışan periyodik iş, bekleyeni olan ama işi olmayan kanalın zincirini yeniden başlatır.

Gönderim işinin zaman aşımı 30 saniye, kurtarma süresi 60 saniyedir. İş hata alırsa River onu yeniden başlatır; 2. adım çift gönderimi önler.

**Kilit sırası:** Gönderim, webhook, kontrol ve bitirme işleri tek transaction'da önce `deliveries` satırlarını `id` sırasıyla, sonra `campaign_stats` satırlarını primary key sırasıyla kilitler. Sayaç yalnızca durumu gerçekten değişen satır kadar değişir.

### Webhook

`POST /webhooks/{channel}` yalnızca iç ağdan açılır, nginx dışarı vermez.

1. `api` ham gövdenin HMAC-SHA256 imzasını ve zaman damgasını kontrol eder. İmza yanlışsa veya damga 5 dakikadan eskiyse 403 döner. Gövde en fazla 1 MB'tır.
2. Tek transaction'da olaylar `ON CONFLICT DO NOTHING` ile `webhook_events` tablosuna ve tek bir unique `webhook.process` işi yazılır. Ardından 200 döner.
3. `worker` işlenmemiş olayları en fazla 1.000'erlik gruplarla alır. Sonuçlar, sayaçlar ve `processed_at` aynı transaction'da yazılır.
4. 5 saniyede bir çalışan periyodik iş, işlenmemiş olay varken işi olmayan durumu düzeltir.
5. İşlenmiş olaylar 7 gün sonra silinir.

**Eşleme:** Olay `delivery_id` etiketiyle bulunur. `delivered` her denemeden kabul edilir ve kesinleşmemiş satırı, `unconfirmed` dahil, `delivered` yapar; tekrar bekleyen kişi de yeniden gönderilmez. Diğer sonuçlar yalnızca `batch_id` satırdakiyle aynıysa uygulanır. Bilinmeyen `delivery_id` loglanır ve işlenmiş sayılır.

| Olay | Sonuç |
|---|---|
| `delivered` | `delivered`; adres kapalıysa açılır |
| `undelivered`, telefona ulaşılamadı (SMS) | Tekrar hakkı varsa `pending` ve `retry`, yoksa `failed` |
| `deferred` (email) | Durum değişmez, beklenir |
| Kalıcı adres hatası | `failed`; adres D45'e göre kapatılır |
| STOP | `skipped`, kanal izni kapanır |
| `spamreport` | Durum değişmez, kanal izni kapanır |
| İçerik reddi | `failed`, neden `content_rejected`; durdurma kontrolü yapılır |
| Tanınmayan hata kodu | `failed`, neden `unrecognized_error`; kod loglanır ve metrikte sayılır |

Kanal `completed` veya `finishing` ise ya da gönderim `unconfirmed` olmuşsa yeni tekrar açılmaz, satır `failed` olur.

### Kontrol işi

- Dakikada bir çalışır. SMS'te 5, email'de 15 dakikadır `provider_sent` olan satırları `batch_id` etiketiyle toplu sorar. Aralık her soruda ikiye katlanır, en fazla 1 saattir.
- Gelen sonuç webhook ile aynı kurallardan geçer.
- SMS'te 1 saat, email'de 72 saat sonra hâlâ sonuç yoksa satır `unconfirmed` olur.
- Sorgu hata alırsa sonuç yok sayılmaz, sonraki turda yeniden sorulur.
- Aynı iş `expires_at` anı geçmiş `pending` satırları `failed` (`expired`), 24 saattir karar verilmemiş `paused` kanalları `finishing` yapar.

### Hata sınıfları

D21'deki tabloya ek olarak:
- 500, 502 ve 504 belirsiz sayılır, çünkü istek provider'a ulaşmış olabilir.
- Kişi hatasında bekleme 1, 5 ve 15 dakikadır, ayardan değişir. Kanal doluysa tekrar daha geç yapılabilir.
- 503 ve bağlantı hatasında kanal `min(2^consecutive_failures saniye, 60)` ve jitter kadar bekler. Satırlar `pending` olur, `attempts` artmaz.
- `Retry-After` yoksa veya okunamıyorsa kanal 5 saniye durur. Yeni süre öncekini kısaltamaz.
- 401 ve 403'te kanal `auth` nedeniyle durur, dakikada bir denenir ve ekranda gösterilir.
- 400 yanıtındaki `context` (örneğin `$.to[17].address`) hatalı kişiyi gösterir. O kişi `failed` olur, diğerleri `pending` durumuna döner ve hakları yanmaz. `context` bir kişiyi göstermiyorsa satırlar `pending` olur ve kampanya kanalı `request_rejected` nedeniyle durdurulur.

### Belirsiz sonuç

1. Yanıtsız kalan veya `sending` durumunda kalıp Valkey'de kabul kaydı bulunmayan satır `unknown` olur. Valkey kapalıysa kayıt yok sayılır.
2. En az 10 saniye sonra provider'a `batch_id` ile sorulur, bulunamazsa 10 saniye sonra bir kez daha.
3. Bulunan kişiler `provider_sent` veya bildirilen sonuç olur. Sorgunun kendisi hata alırsa "bulunamadı" sayılmaz, beklenip yeniden sorulur.
4. Bulunamayan satır `pending` olur ve izin kontrolü dahil zincire yeniden girer. İki tekrardan sonra hâlâ belirsizse `failed`, neden `unknown_outcome`.

### Durdurma ve bitiş

- **Sistem:** Bir batch'in bütün kişileri `content_rejected` olduğunda kanal, nedeni `accepted_reason` ile aynı değilse `paused` olur.
- **Pazarlamacı:** `pause` yalnızca `sending`, `resume` ve `finish` yalnızca `paused` kanalda çalışır. Üçü de koşullu `UPDATE`'tir. `resume` ve `finish` isteği ekranda görünen `paused_at` değerini taşır; geç gelen eski istek yeni bir durdurmayı kaldıramaz.
- **`resume`:** Kanal `sending` olur, `accepted_reason` yazılır, `expires_at` durdurulan süre kadar ileri alınır ve gönderim işi açılır.
- **`finish`:** Kanal `finishing` olur. River işi kalan `pending` satırları 5.000'erlik parçalarla `skipped` yapar; neden pazarlamacı bitirdiyse `cancelled`, süre dolduysa `pause_expired` olur.
- Yoldaki istek durdurulmaz, sonucu normal işlenir.

**Tamamlanma:** `expanded_at` dolu, kanal `sending` veya `finishing` ve `pending`, `sending`, `unknown` satır yoksa kanal `completed` olur. SMS'te ayrıca `provider_sent` satır kalmamalıdır. Son kanal da bitince aynı transaction'da kampanya `completed` olur. Kontrolü, son satırı değiştiren iş yapar.

`deliveries` satırları bitişten 7 gün sonra silinir, sayaçlar kalır.

## 7. Canlı takip

- `api`, ekranı açık olan her kampanyanın durumunu ve `campaign_stats` sayılarını saniyede bir okur ve değiştiyse SSE ile yollar.
- Aynı kampanyayı izleyen bütün sekmeler tek okumayı paylaşır. İzleyen yoksa okuma yapılmaz.
- Üstte kanal başına hedef ve farklı kişi sayısı durur: "3.000 SMS, 5.000 email, 6.200 farklı kişi". Farklı kişi sayısı sabittir, sonuçlarla değişmez.
- SMS ve email ayrı izlenir. Her kanal için ekran: hedef, teslim edilen, sonuç bekleyen, tekrar denenecek, bekleyen, atlanan, başarısız ve doğrulanamayan sayıları; nedenler; kanalın bekleme nedeni ve bitiş anı.
- Sonuç bekleyen sayısı `provider_sent`, `sending` ve `unknown` satırların toplamıdır. Tekrar denenecek sayısı `reason = 'retry'` olan `pending` satırlar, bekleyen sayısı diğer `pending` satırlardır. Bitir penceresindeki kalan kişi sayısı bu iki `pending` sayısının toplamıdır.
- Hazırlama bitince durum sayılarının toplamı her an hedefe eşittir. `queued` sırasında sayılar yerine "Alıcılar hazırlanıyor" yazar.
- `paused` kanalda neden, etkilenen sayı, kalan karar süresi ve **Devam et**, **Bitir** düğmeleri görünür. Devam etmenin sonucu düğmenin yanında yazar.
- Tamamlanmış kampanyada sonuç bekleyen varsa ayrıca yazılır ve sayılar güncellenmeye devam eder.

## 8. HTTP API

| Yöntem | Yol | İş |
|---|---|---|
| POST | `/api/campaigns` | İstekten kampanya oluşturur |
| GET | `/api/meta` | Çalışma modu, model, örnek istekler ve örnek talimatlar |
| GET | `/api/campaigns`, `/api/campaigns/:id` | Yalnızca kendi kampanyaları |
| GET | `/api/campaigns/:id/events` | SSE |
| POST | `/api/campaigns/:id/audience/revise` | Kitleyi talimatla değiştirir |
| POST | `/api/campaigns/:id/content/generate` | Seçili kanalların eksik metinlerini tek çağrıda üretir |
| POST | `/api/campaigns/:id/content/:channel/revise` | Metni talimatla değiştirir |
| POST | `/api/campaigns/:id/generations/:generationId/retry` | Başarısız üretimi yeniden kuyruğa koyar |
| PATCH | `/api/campaigns/:id/content/:channel` | Elle düzenler |
| PATCH | `/api/campaigns/:id/channels` | Kanalları değiştirir |
| POST | `/api/campaigns/:id/acknowledge-unsupported` | Desteklenmeyen koşulları onaylar |
| PATCH | `/api/campaigns/:id/audience` | "Kapalı adresleri de dene" anahtarını değiştirir, yeni sayıyı döner |
| POST | `/api/campaigns/:id/launch` | Başlatır |
| POST | `/api/campaigns/:id/channels/:channel/pause` | Gönderimi durdurur |
| POST | `/api/campaigns/:id/channels/:channel/resume` | Durdurulan gönderimi sürdürür |
| POST | `/api/campaigns/:id/channels/:channel/finish` | Durdurulan gönderimi bitirir |

- `GET /api/campaigns`, durdurulmuş kanalı olan kampanyaları başta döner ve en yakın karar süresinin bitişini ekler. Liste bunları "Karar bekliyor" olarak gösterir.
- Liste her kampanya için istek, `created_at`, kanallar ve durum döner. Alıcıları hazırlanmışsa kanal başına `target_count` da gelir; taslak için kitle sorgusu çalışmaz.
- Test modunda örnek dışı metin 422 `test_mode_example_only` alır (§5, Test modu).
- Kampanya oluşturma, `content/generate`, iki `revise` ve `acknowledge-unsupported` AI çağrısı başlatabildiği için `Idempotency-Key` ister (§5).
- Başlatılmamış kampanyayı değiştiren her istek `version` taşır, eskiyse 409 döner. Durdurma isteklerinin koşulu kanalın durumudur (§6), uymazsa 409 döner.
- Kitle değişirse desteklenmeyen koşul onayı sıfırlanır.
- Başkasının kampanyası 404 döner.
- Cookie `HttpOnly` ve `SameSite=Strict`; değiştiren isteklerde `Origin` kontrol edilir.
- `/livez`, `/readyz` ve `/metrics` web adresinden değil, servislerin kendi yerel portlarından açılır. Adresler README'de yazar.

### `GET /api/campaigns/:id`

```json
{
  "id": "0199…", "prompt": "…", "status": "sending", "version": 7,
  "server_time": "…",
  "rejection_reason": null,
  "failure": null,
  "generation": {"id": "0199…", "kind": "content", "status": "running", "run": 1, "error": null},
  "audience": {
    "description": "Son 30 günde sepetine ürün ekleyen …",
    "everyone": false,
    "unique_recipients": 6200,
    "include_blocked": false,
    "unsupported": [], "unsupported_acknowledged": false
  },
  "channels": [
    {
      "channel": "sms", "enabled": true, "recipients": 3000,
      "blocked": [{"reason": "landline", "count": 7}],
      "content": {"text": "…", "opt_out_text": "…", "issues": [{"field": "text", "code": "too_long", "severity": "error"}]},
      "delivery": {
        "status": "paused", "target": 3000,
        "counts": {"delivered": 612, "awaiting": 88, "pending": 2063, "retry": 9, "skipped": 14, "failed": 214, "unconfirmed": 0},
        "reasons": [{"status": "failed", "reason": "content_rejected", "count": 200}],
        "wait": null,
        "pause": {"by": "system", "reason": "content_rejected", "affected": 200, "paused_at": "…", "decide_by": "…"}
      }
    }
  ]
}
```

- `generation` süren üretimdir; süren yoksa sonuncusudur. `kind`: `rule`, `content`, `audience_revision`, `sms_revision`, `email_revision`. `status` değerleri `ai_calls` ile aynıdır.
- `failure`: `{"stage": "rule" | "expansion", "code": "…"}`. `wait`: `{"reason": "rate_limited" | "unavailable" | "auth", "until": "…"}`.
- `delivery` başlatmadan önce, `content` metin yokken `null`'dır. `failure`, `wait` ve `pause` yalnızca geçerliyken doludur. `pause.by`: `system` veya `user`.
- Email'in `content` alanları: `subject`, `heading`, `paragraphs`, `button_text`, `button_url`, `opt_out_text`, `issues`. `issues[].severity`: `error` başlatmayı engeller, `warning` engellemez.
- `issues[].code`: `too_long`, `empty`, `unknown_variable`, `link_not_allowed` hatadır; `discount_changed` uyarıdır. `blocked[].reason`: `landline`, `invalid_format`, `unknown_number`, `mailbox_not_found`. Ekran bilmediği kodda genel bir açıklama gösterir.
- `delivery.reasons[].reason`, duruma göre:
  - `skipped`: `consent_revoked`, `rule_mismatch`, `address_blocked`, `cancelled`, `pause_expired`
  - `failed`: `landline`, `invalid_format`, `unknown_number`, `mailbox_not_found`, `mailbox_full`, `unreachable`, `content_rejected`, `recipient_rejected`, `unrecognized_error`, `unresolved_variable`, `unknown_outcome`, `expired`
  - `unconfirmed`: `no_result`
- `pause.reason`: sistem durdurduysa `content_rejected` veya `request_rejected`, pazarlamacı durdurduysa `user`. `affected`, kanalı durduran turda reddedilen kişi sayısıdır; pazarlamacı durdurduysa 0'dır.
- Yedi sayıyı backend hazır verir, toplamları her yanıtta `target` değerine eşittir; ekran gönderim durumlarını toplamaz. Neden kodlarının Türkçesi ekrandadır, bilinmeyen kodlar "Diğer nedenler" altında toplanır.
- `pause` gövdesi `{}`, `resume` ve `finish` gövdesi `{"paused_at": "…"}`'dir. Değer mikrosaniyesiyle, değişmeden gidip gelir.
- Kampanyayı değiştiren her istek, commit'ten sonraki tam durumu döner.
- `unsupported`, desteklenmeyen koşulların Türkçe metinlerinin listesidir.
- `server_time`, durumun veritabanından okunduğu andır (DB saati). Geri sayımı bilgisayarın yanlış saatinden korur; ekran, gösterdiğinden eski `server_time` taşıyan durumu atar. Tek başına değişmesi `state` olayı yollatmaz.

### `GET /api/campaigns` ve `GET /api/meta`

- Liste öğesi: `id`, `prompt`, `status`, `created_at`, `channels` (`channel` ve `target`; taslakta `target` `null`'dır), `decide_by` (durdurulmuş kanal yoksa `null`).
- Meta: `mode` (`test` veya `live`), `example_prompts` (`title`, `text`), `example_instructions` (`audience`, `sms`, `email`; her biri metin listesi).

### Hata yanıtları

Gövde: `{"code": "…"}`. 409 kodları: `generation_in_progress`, `stale_version`, `already_launched`, `channel_state_changed`, `invalid_key`. Ekran 409 alınca güncel durumu ister.

### SSE olayları

| Olay | `id` | İçerik |
|---|---|---|
| `state` | Yok | `GET /api/campaigns/:id` ile aynı tam durum. Her bağlantının ilk olayıdır, sonra her değişiklikte gelir |
| `draft` | Çalıştırma numarası ve Valkey kayıt ID'si | `run`, `field`, `delta` ve `replay`. `replay`, bağlantı açılırken gönderilen eski parçalarda `true`'dur; ekran bunları harf harf oynatmadan gösterir. `field`: `sms.text`, `email.subject`, `email.heading`, `email.paragraphs.N`, `email.button_text` |
| `draft_reset` | Yok | Ekrandaki taslağı siler; çalıştırma numarasını taşır. Numara 1'den büyükse ekran yazımın baştan başladığını yazar |
| `ping` | Yok | 15 saniyede bir. Yorum satırı değil olaydır, çünkü JavaScript yorum satırını göremez |

- `state` olayından sonra süren üretim varsa taslak gelir. `Last-Event-ID` süren çalıştırmaya aitse yalnızca sonraki parçalar gider. Başlık yoksa, eski çalıştırmaya aitse veya kayıt bulunamıyorsa önce `draft_reset`, sonra taslağın tamamı gider.
- `state`, `ping` ve `draft_reset` olaylarının kimliği yoktur; devam noktasını bozmazlar.
- Ekranın yeniden bağlanma, sekme ve cache kuralları D52'dedir.

## 9. Mock provider

Davranışı Twilio'yu örnek alır (D42), birebir kopyası değildir.

| Yol | Davranış |
|---|---|
| `POST /v1/{channel}/messages` | Tek `content` ve `to[]` alır. Her alıcıda `address`, `variables` ve `tags` bulunur. 202 ve `operationId` döner |
| `GET /v1/{channel}/messages?batch_id=` | O batch'te kabul edilen kişilerin etiketlerini, durumunu ve hata kodunu döner |
| `POST /admin/scenario` | Testler için sıradaki yanıtları ve webhook davranışını belirler |
| `GET /admin/received` | Kabul edilen ve gerçekten "teslim edilen" mesajları verir |

- Kanal başına kayan 1 saniyelik pencerede 100 alıcı sınırını kendisi uygular.
- Sonuçları imzalı webhook ile, etiketleri geri yollayarak bildirir. SMS webhook'u 5xx yanıtında yeniden denenmez, email webhook'u uzayan aralıklarla yeniden denenir.
- Rastgele hata, gecikme ve 429 oranları ayardan gelir. `Retry-After` sırayla saniye ve HTTP tarihi olarak döner.
- **İstek hataları:** 429, 503, 500, 401, kişiyi gösteren ve göstermeyen 400, kabul edip yanıt vermeme.
- **Kişi sonuçları:** teslim, telefon kapalı (30003), numara bilinmiyor (30005), sabit hat (30006), spam filtresi (30007), STOP (21610), var olmayan email, geciken email, spam şikâyeti.
- **Webhook sorunları:** geç, çift, sırasız ve hiç gelmeyen.
- Kalıcı adres hataları adrese göre sabittir: sabit hat her zaman sabit hattır. Rastgele olsaydı her kampanya sağlam adresleri kapatır ve hazır kitleler erirdi.
- `/admin` yalnızca iç ağdan erişilir.

## 10. Seed

- 10.000 müşteri, sabit rastgelelik anahtarı, kurulum anına göre tarihler.
- D25'teki kitleler tam sayıyla üretilir; örnek istekler arayüzde tıklanabilir ve yalnızca kutuyu doldurur.
- Pencereli kurallar için olaylar pencere sınırından en az 7 gün uzağa yerleştirilir; kitleler kurulumdan sonraki hafta boyunca değişmez.
- İzin değiştirici varsayılan olarak 5 saniyede 10 rastgele müşterinin iznini tersine çevirir ve 2 dakika sonra eski haline döndürür. Aynı anda en fazla yaklaşık 240 müşteri değişiktir. Geri dönüş bilgisi DB'de tutulur. Ayarla kapanır. River'ın periyodik işi olduğu için birden çok worker'da tek kopya çalışır.

## 11. Gözlemlenebilirlik

- İz: istek → River işi → AI çağrısı; başlatma → River işi → hazırlama → batch → provider → webhook. Webhook, `batch_id` ile asıl ize bağlanır. River işi iz bilgisini taşır.
- Metrikler: kanal ve nedene göre gönderim, retry, 429, belirsiz sonuç, sonuç bekleyen gönderim, doğrulanamayan gönderim, webhook gecikmesi, çift ve reddedilen webhook, kontrol işinin bulduğu sonuç, durdurulan kanal, kapatılan adres, olası çift gönderim, kurtarılan iş, yeniden başlatılan zincir, bekleyen satır, en eski bekleyen River işinin yaşı, provider süresi, AI çağrısı, token ve maliyet, çökme sonrası yeniden çağrılan veya kayıtlı yanıttan kurtarılan üretim, Valkey hatası, kabul kaydından kurtarılan gönderim.
- Loglara prompt, telefon ve email yazılmaz.

## 12. Testler

- `make test`: birim ve entegrasyon testleri; arayüz testleri de tarayıcı içeren bir container'da burada çalışır. Docker ve Go gerekir, API key gerekmez. Container'lar sonunda silinir.
- `make eval`: gerçek LLM, yaklaşık 40 örnek. API key ister, başlamadan tahmini maliyeti yazar.

DECISIONS.md D28'deki durumlara ek olarak kanıtlanacaklar:
- Eşzamanlı iki başlatma isteğinden yalnızca biri başarılı olur.
- Eşzamanlı AI istekleri günlük tavanı aşamaz.
- Kural değerindeki SQL parçası parametre olarak kalır.
- Hazırlama yarıda kesilip tekrarlanınca kimse eksik kalmaz.
- Sayaçların toplamı her zaman `deliveries` satır sayısına eşittir.

## 13. Bilinçli olarak yapılmayanlar

İleri tarihli gönderim, başlatılmış kampanyanın metnini değiştirme, müşteri ekranı, kampanyalar arası tekrar kontrolü, birden çok `api` kopyası, gelen SMS'i işleme (STOP bilgisi provider'dan gelir), kullanıcı grubu başına template, HTTPS sonlandırma.
