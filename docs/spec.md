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
| `runner` | Senaryo koşusunu yürütür ve denetler, sahte AI'ı içerir (§14). Tek kopya çalışır, kayıtları kendi volume'undadır |
| `gate` | Docker soketini gören tek servis. Sabit listedeki servisleri süreli öldürür ve geri açar (§14) |

**Teknolojiler:** Go 1.27.4+, Fiber v3, pgx, goose, River, valkey-go, Bifrost, koanf, zap, OpenTelemetry, `encoding/json/v2` (D57); React, TypeScript, Vite, TanStack Router ve Query, shadcn (Base UI), Zod; testte Vitest, jsdom, Testing Library, MSW (D53).

`api` ve `worker` aynı Go modülündedir. İkisi de açılırken aynı Postgres kilidi altında sırayla goose migration'larını, River migration'ını ve `customers` boşsa seed'i çalıştırır. Seed tek transaction'dır, `down` migration'ı yazılmaz.

`.env` içinde `AI_API_KEY` varsa canlı mod, yoksa test modu (mock LLM) çalışır. `GET /api/meta` modu ve örnekleri döner, key'i asla dönmez; arayüz modu rozet olarak gösterir. `.env` git'e girmez, `.env.example` girer.

**Ayarlar (D57):** `AI_API_KEY` dışındaki adlar `SCC_` ile başlar. Key yalnızca `worker`'a verilir. `SCC_AI_PROVIDER` key'in sahibini söyler: `anthropic` (varsayılan), `openai`, `qwencloud` veya `openrouter`; `SCC_AI_MODEL` boşsa o provider'ın varsayılan modeli kullanılır (D29). Compose `api`'ye key'in var olup olmadığını `SCC_LIVE_MODE` ile bildirir. Boş değer verilmemiş sayılır. Bilinmeyen `SCC_*` adı veya hatalı değer varsa süreç açılmaz ve bütün hataları birlikte yazar.

**Düzgün kapanma:** Servis kapanma sinyali alınca hazır olmadığını bildirir. `worker` yeni iş almaz ve süren 100 kişilik işi bitirir; zincirin sonraki işini başka worker alır. Süren AI üretimini de bitirir. `api` açık istekleri 10 saniye, River süren işleri 130 saniye bekler; `worker` için Compose bekleme süresi 150 saniyedir, çünkü AI üretimi 2 dakika sürebilir. Sıra: hazır değil bilgisi, HTTP veya River, arka plan yazmaları, Valkey, Postgres, telemetry.

### Sorumluluk alanları

Kod düzeni [design/backend.md](design/backend.md) dosyasındadır (D38). Aşağıdaki tablo klasörleri değil, hangi işin nereye ait olduğunu gösterir.

| Alan | Tablolar | Sorumluluğu |
|---|---|---|
| `audience` | `customers`, `customer_consents`, `customer_behaviors`, `address_blocks` | Katalog, kural doğrulama, sayma, ID listesi, son kontrol, izin ve adres kapatma |
| `composer` | `ai_calls`, `ai_budget` | Kural üretme, içerik üretme, içerik doğrulama |
| `campaign` | `campaigns` | Kampanya durumu, düzenleme, başlatma |
| `delivery` | `campaign_channels`, `campaign_stats`, `deliveries`, `channel_state`, `webhook_events` | Hazırlama, gönderim, webhook, kontrol işi, iptal, sayaçlar |

Postgres 18 kullanılır. Uygulama tabloları `public`, River tabloları `river` şemasındadır (D56).

Kampanyanın durumu, onu değiştiren transaction'da koşullu olarak yazılır; ayrı durum olayı yoktur (D54).

## 3. Veri modeli

| Tablo | Kolonlar ve kurallar |
|---|---|
| `customers` | `id`, `first_name`, `last_name`, `email`, `phone`, `city`, `birth_date`, `gender`, `registered_at` |
| `customer_consents` | `customer_id`, `channel`, `allowed`, `updated_at`. PK: `customer_id + channel`. Yalnızca anlık değer; satır yoksa izin yoktur |
| `customer_behaviors` | `id`, `customer_id`, `behavior_type`, `occurred_at`, `properties` (JSONB). Bir olay bir satırdır |
| `campaigns` | `id`, `owner_id`, `prompt`, `status`, `version`, `generation_id`, `brief`, `rule`, `unsupported`, `unsupported_ack_at`, `include_blocked`, `channels`, `recipient_counts`, `rejection_reason`, `failure_stage` (`rule`, `expansion`), `failure_code`, `sms_text`, `email_content`, `unique_recipient_count`, `created_at`, `launched_at`, `expanded_at`, `finished_at` |
| `address_blocks` | `id`, `customer_id`, `channel`, `address_hash`, `reason`, `provider_code`, `campaign_id`, `created_at`, `blocked_at`, `lifted_at`. Unique: `campaign_id + customer_id + channel` |
| `campaign_channels` | `campaign_id`, `channel`, `status`, `target_count`, `last_served_at`, `cancel_reason` (`user`, `content_rejected`, `request_rejected`), `finished_at` |
| `campaign_stats` | `campaign_id`, `channel`, `status`, `reason`, `count`. PK: ilk dört kolon |
| `deliveries` | `id`, `campaign_id`, `customer_id`, `channel`, `status`, `reason`, `attempts`, `ambiguous_attempts`, `not_found_answers`, `next_attempt_at`, `batch_id`, `provider_sent_at`, `next_check_at`. Unique: `campaign_id + customer_id + channel` |
| `webhook_events` | `event_id` (PK), `delivery_id`, `batch_id`, `status`, `error_code`, `occurred_at`, `received_at`, `processed_at`. Telefon, email ve ham gövde saklanmaz |
| `channel_state` | `channel`, `next_send_at`, `turn_no`, `paused_until`, `pause_reason`, `consecutive_failures` |
| `ai_calls` | `id`, `campaign_id`, `kind`, `instruction`, `model`, `status` (`queued`, `running`, `succeeded`, `failed`), `runs`, `run_started_at`, `retry_base`, `raw_response`, `corrected`, `error`, token sayıları, `cost_usd`. Bir satır bir üretimdir; otomatik düzeltme ve retry aynı satıra eklenir |
| `ai_budget` | `day`, `reserved_usd`, `spent_usd` |

- `campaigns.channels` seçili kanalları tutar; kapatılan kanalın metni silinmez. `email_content` konu, başlık, paragraflar ve buton yazısını ayrı alanlar olarak saklar (D30).
- Birlikte dolan kolonlar `CHECK` ile korunur: `cancel_reason` yalnızca `cancelling` ve `cancelled` kanalda, `failure_stage` ve `failure_code` yalnızca `failed` kampanyada doludur. `deliveries.next_attempt_at` yalnızca `reason = 'retry'` olan `pending` satırda doludur.
- `campaigns.recipient_counts`, hazırlıkta gösterilen sayılardır: kanal başına kişi, nedene göre kapalı adres ve farklı kişi. Kural, kanal veya `include_blocked` değişince aynı transaction'da yeniden hesaplanır; canlı yayın kitle sorgusu çalıştırmaz. Başlatma sayıyı yeniden hesaplamaz, kesin hedefi alıcı hazırlama belirler.
- **Tipler:** `customers.id` ve `customer_behaviors.id` seed'in verdiği `bigint`, diğer ID'ler UUIDv7'dir. `deliveries.id` değerini veritabanı `uuidv7()` ile üretir. Durum, kanal ve nedenler `text`'tir; durum ve kanal `CHECK` ile sınırlanır. Zamanlar `timestamptz`'dir.
- **JSONB alanlar:** `brief`, `rule`, `unsupported`, `recipient_counts`, `email_content`, `properties`. `ai_calls.raw_response` düz `text`'tir, çünkü yarıda kesilmiş yanıt geçerli JSON değildir.
- **Foreign key'ler** tablolar arasındaki bütün ID'lerde vardır. `webhook_events.delivery_id` ve `batch_id` hariçtir. `campaigns.generation_id` commit anında denetlenir (`DEFERRABLE INITIALLY DEFERRED`), çünkü yeni kampanya üretim satırından önce yazılır.
- `customer_behaviors` üzerinde primary key dışında tek index vardır: `(customer_id, behavior_type, occurred_at)`. Özellik başına index açılmaz. Özellik değerlerinin tipini yazarken katalog doğrular.
- Sıradaki kişileri seçmek için `deliveries` üzerinde yalnızca `pending` satırları kapsayan `(channel, campaign_id, next_attempt_at)` index'i vardır. `batch_id`, sonuç bekleyenlerin `next_check_at` kolonu ve yalnızca `sending` satırlar için `channel` de index'lidir.
- Diğer index'ler: `campaigns (owner_id, created_at DESC)`, `ai_calls (campaign_id)`, işlenmemiş `webhook_events (received_at)`, kapalı `address_blocks (customer_id, channel)`.
- `address_blocks`: `blocked_at` dolu, `lifted_at` boş ve `address_hash` müşterinin şimdiki adresiyle aynıysa adres kapalıdır. `blocked_at` boş satır, 30005 için sayılan ilk hatadır.

### Kampanya durumları

`generating` → `ready` → `queued` → `sending` → `completed`

- `generating` → `rejected`: istek kampanya değildir veya AI'ı yönlendirmeye çalışan bir bölüm içerir (D12).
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
| `cancelling` | İptal edildi, kalan satırlar `skipped` yapılıyor |
| `cancelled` | İptal tamamlandı, yeni mesaj gitmez |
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
| `skipped` | İzin, kural, kapalı adres veya iptal nedeniyle gönderilmedi | Evet |
| `unconfirmed` | Sonuç hiç öğrenilemedi, tekrar gönderilmez | Yalnızca geç gelen sonuçla `delivered`, `failed` veya `skipped` olur |

Tekrar bekleyen kişi `pending` durumunda, `reason = 'retry'` ve dolu `next_attempt_at` ile durur; sayaçta ilk gönderimlerden bu şekilde ayrılır. İlk gönderimde `next_attempt_at` boştur. Kanal beklemesi (429, 503) kişiyi önceki haline döndürür: ilk gönderim ilk, tekrar tekrar kalır.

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

**SQL:** Kolon adları ve operatörler koddaki sabitlerden, bütün değerler parametreden gelir. `where` koşullarının hepsini aynı olay, yani aynı satır sağlamalıdır. Olaylar bir kez okunur ve her koşul müşteri başına `count(*) FILTER (…)` veya `sum(…) FILTER (…)` ile hesaplanır; eşleşen olayı olmayan müşterinin değeri 0'dır. Sayım, hazırlama ve son kontrol aynı SQL'i kullanır; son kontrol buna en fazla 100 müşteri ID'si ekler.

**Zaman:** Pencere başlangıcı kampanyanın başlatıldığı ana göre sabitlenir, bitişi açıktır. Böylece başlatmadan sonraki alışveriş de görülür.

Kural ekranda Türkçe cümle olarak gösterilir. Cümleyi AI değil, backend kuraldan üretir.

## 5. AI

### Çağrılar

| | Kural | İçerik |
|---|---|---|
| Girdi | Kullanıcı isteği ve katalog | Kural çağrısından gelen `brief` ve kanallar. Ham istek gönderilmez |
| Çıktı | `attack` (doluysa istek reddedilir), `is_campaign`, `rejection_reason`, `channels`, `rule`, `everyone`, `brief`, `unsupported_conditions` | `sms_text`; `email.subject`, `heading`, `paragraphs`, `button_text` |
| Geçersizse | 1 otomatik düzeltme | Hata ekranda gösterilir |

Düzeltme hakkı çağrıdan önce `ai_calls.corrected` ile işaretlenir. Düzeltme sırasında `worker` ölürse ikinci bir düzeltme yapılmaz, üretim `invalid_output` ile biter. Bu çağrı `runs` değerini artırmaz, çünkü `runs` yazımın yarıda kaldığını gösterir. İstekteki koşulların hiçbiri desteklenmiyorsa boş kural oluşur; kampanya nedeniyle birlikte `rejected` olur.

`brief`: teklif, indirim yüzdesi, ton ve amaç. İstekte kanal yoksa iki kanal da seçilir; pazarlamacı ekrandan değiştirebilir.

### Çıktı kontrolü

1. Bitiş nedeni: kesilmiş, reddedilmiş veya `schema_enforcement_failed` yanıt kullanılmaz.
2. JSON, Go tiplerine bilinmeyen alan kabul edilmeden çevrilir.
3. İçerik kuralları:
   - SMS ret metni dahil en fazla 160 (yazılabilen kısım 147), konu en fazla 80 karakter (Unicode karakter sayısı).
   - Ret metnini backend ekler; önizleme onu da gösterir.
   - SMS ve konuda değişken yoktur. Email gövdesinde yalnızca `{{first_name}}` ve `{{last_name}}` geçerlidir. `{%` hiçbir metinde geçemez, çünkü provider'ın şablon dilinde komuttur (`unknown_variable`).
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
- Senaryo koşusunun sabit istek metni de kabul edilir, ama `GET /api/meta` yanıtında yer almaz (§14).
- Örnekten oluşmamış bir kampanyada, örneğin canlı modda açılıp key kaldırıldıysa, AI çağrısı gerektiren her istek aynı yanıtı alır.

### Maliyet ve retry

- Çağrıdan önce en yüksek olası maliyet `ai_budget` içinde tek bir koşullu `UPDATE` ile ayrılır. Yer yoksa çağrı yapılmaz. Sonuçta gerçek maliyet yazılır.
- Fiyatı bilinmeyen model ile uygulama açılmaz; bedava sayılmaz.
- `ai_calls.error` kodları: `provider_unavailable`, `truncated`, `refused`, `invalid_output`, `budget_exhausted`, `interrupted` (iki çalıştırma da yarıda kaldı). **Tekrar dene**, `truncated`, `refused` ve `invalid_output` için `raw_response` değerini siler. Tekrar kararını use case verir.
- Yarıda kesilen çağrının gerçek maliyeti bilinmediği için ayrılan tutar harcanmış sayılır.
- Bifrost retry'ı kapalıdır. 429 ve 5xx için 1 kez tekrar edilir, `Retry-After` uygulanır. Timeout ve ekrana metin akmaya başladıktan sonraki hatalar tekrar edilmez.
- İstek limiti: kimlik başına dakikada 10, IP başına dakikada 30. Yalnızca AI çağrısı başlatabilen isteklere uygulanır, **Tekrar dene** dahil; `GET` ve elle düzenleme sayılmaz. 429 yanıtı `Retry-After` taşır. IP yalnızca kendi nginx'imizin başlığından okunur.

### Tekrarlanan istekler

AI çağrısı başlatabilen istekler `Idempotency-Key` başlığında UUIDv7 taşır. Kampanya oluştururken bu değer `campaigns.id`, diğerlerinde `ai_calls.id` olur. İsteğin kendi açmadığı ek üretimlerin ID'sini backend üretir.

1. **Key kontrolü `version`'dan önce yapılır.** Satır aynı kimliğe, aynı kampanyaya ve aynı tür işleme aitse, üretim sürse de bitse de 200 ve kampanyanın güncel hali döner. Aksi halde 409 `invalid_key` döner, başka bilgi verilmez. 409 `generation_in_progress` yalnızca başka bir üretim sürerken gelir.
2. **Kilit:** Tek transaction'da `UPDATE campaigns SET generation_id = key` yalnızca `status = 'ready'`, `version` uyuyor ve kilit boşsa çalışır; ardından `ai_calls` satırı ve `ai.generate` River işi yazılır. Yeni kampanya kilitli oluşur. Hiç satır değişmezse iş eklenmez, 409 döner.
3. **Sonuç** yalnızca `generation_id` hâlâ bu üretime aitse yazılır, `version` artar ve kilit açılır. Başarısız üretim de kilidi açar.
4. **Tekrar dene:** Tek transaction'da istekteki `run` satırdaki `runs` ile aynıysa `failed` olan satır `queued` yapılır, `retry_base = runs` yazılır, kilit alınır ve yeni River işi yazılır. Sorun yanıtın kendisindeyse veya düzeltme çağrısı kullanıldıysa `raw_response` silinir. Yalnızca kampanya `ready` ise veya `failure_stage = 'rule'` ile `failed` ise çalışır. Satır değişmezse 409 döner.
5. Elle düzenleme, kanal değiştirme ve başlatma, kilit doluyken 409 alır. Koşul, `campaigns` satırını değiştiren `UPDATE` içindedir.

Ekran key'i niyet başına üretir. Bağlantı hatasında aynı key ile tekrar dener. Kullanıcı yeni bir talimat verirse, metni öncekiyle aynı olsa bile yeni key üretir.

### Üretim işi ve akış

`ai.generate` işi ayrı bir River kuyruğundadır. İşin içinde yalnızca üretim ID'si bulunur. Zaman aşımı 2 dakikadır.

1. **Kayıtlı yanıt:** `raw_response` doluysa 5. adıma geçilir. Boşsa ve Valkey'de bu üretimin `retry_base`'den büyük numaralı bir çalıştırmasının `done` kaydı varsa oradaki yanıt Postgres'e yazılır ve 5. adıma geçilir.
2. **Çağrı hakkı:** Koşullu `UPDATE` ile `runs` artırılır. Aynı yazmada `run_started_at`, Postgres saatiyle çalıştırmanın başlangıcı olur. `runs - retry_base` 2'yi aşacaksa: son çalıştırma başlayalı 150 saniye geçmediyse iş kalan süre kadar ertelenir, geçtiyse üretim `failed` olur. `runs` hiç sıfırlanmaz. Bu sayı River'ın deneme sayısından bağımsızdır.
3. **Akış:** AI çağrılır. Gelen JSON'dan ayıklanan metin parçaları 50 ms'de bir birleştirilip `gen:{id}:{run}` Valkey Stream'ine yazılır. Yanıt tamamlanınca ham hali `done` kaydı olarak eklenir. Stream 1 saat sonra silinir.
4. **Ham yanıt** doğrulanmadan önce Postgres'e yazılır.
5. **Sonuç** doğrulanır. Kampanya, üretim satırı ve kilit tek transaction'da güncellenir. İçerik üretimi gerekiyorsa sonraki `ai.generate` işi aynı transaction'da eklenir ve kilit korunur.

Sonuç yalnızca `generation_id` ve `runs` hâlâ bu çalıştırmaya aitse yazılır; takılıp sonradan uyanan iş bir şey değiştirmez. Dakikalık kontrol, işi kalmamış üretimi `interrupted` ile bitirir; son çalıştırması 150 saniyeden yeniyse dokunmaz (D27). AI'ın döndürdüğü hatalar River tekrarı başlatmaz, işin içinde ele alınır.

**Ekran:** `api` stream'i okuyup SSE ile iletir (§8, SSE olayları). `api` ayrıca üretimin durumunu saniyede bir Postgres'ten okur; bitişi ve son metni oradan alır.

**Valkey kapalıysa** yazma ve okuma hataları loglanır, üretim sürer ve sonuç bitince Postgres'ten gösterilir.

## 6. Gönderim

### Başlatma

Önce kampanya okunur ve kontroller bellekte yapılır (optimistic concurrency). Sonra tek transaction: `UPDATE campaigns SET status = 'queued', version = version + 1 ... WHERE id, owner_id, status = 'ready', version uyuyor ve üretim kilidi boşsa`, ardından alıcı hazırlama işi. Hiç satır değişmezse iş eklenmez ve 409 döner. Başlatma öncesinde içerik geçerli, desteklenmeyen koşullar onaylı ve seçili her kanalın sayısı 0'dan büyük olmalıdır.

### Hazırlama

1. River işi bir worker'a verir. Aynı kampanya için ikinci bir iş açılmaz.
2. Worker kuralı ve kanalları `campaigns` satırından okur; satır artık değişmez.
3. Tek transaction açılır ve önce `campaigns` satırı `status = 'queued'` koşuluyla kilitlenir. Koşul tutmazsa iş zaten yapılmıştır, çıkılır. İşin ikinci kopyası bu kilitte bekler.
4. Her kanal için kurala uyan, izni olan ve adresi açık kişiler tek bir `INSERT … SELECT … ON CONFLICT DO NOTHING` ile `deliveries` tablosuna yazılır; ID'ler Go'ya taşınmaz.
5. Aynı transaction'da `campaign_channels` satırı (`sending`), `target_count`, `pending` sayacı, `campaigns.unique_recipient_count` (yazılan `deliveries` satırlarındaki farklı müşteri sayısı), `expanded_at`, kampanyanın `sending` durumu ve kanalın gönderim işi yazılır. Kitlesi 0'a düşen kanal hedef 0 ile doğrudan `completed` olur; bütün kanallar öyleyse kampanya da `completed` olur.
6. Yarıda kalırsa hiçbir şey yazılmamış olur ve iş baştan çalışır.
7. İş zaman aşımı 5 dakika, deneme sayısı 5'tir; çöken iş en geç 6 dakikada yeniden başlar. Hakkı biten işin kampanyasını dakikada bir çalışan kontrol `failed` (`failure_stage = 'expansion'`) yapar; böylece son denemede çöken worker kampanyayı askıda bırakmaz.

### Gönderim zinciri

Her kanalın kendi River kuyruğu ve aynı anda en fazla bir gönderim işi vardır. Bunu River'ın kanal bazlı unique işi sağlar. Bir iş, yani bir tur, şu adımları izler:

1. **Yarım kalanlar:** Kanalda `sending` kalmış satır varsa önceki iş yarıda kesilmiştir. `batch_id` ile Valkey'deki kabul kaydına bakılır; kayıt varsa satırlar `provider_sent` olur, yoksa `unknown` olur. Zamanı gelen `unknown` satırlar provider'a sorulur. Bu adım bekleme kontrolünden öncedir, çünkü kanal beklerken de provider'a sorulabilir; bir işin sorgulara ayırdığı süre 10 saniyedir.
2. **Durum:** Kanal beklemedeyse sonraki işi `paused_until` anına açar ve biter.
3. **Kampanya seçimi:** `campaign_channels.status = 'sending'` olan ve zamanı gelmiş bekleyeni bulunan kampanyalardan `last_served_at` değeri en eski olan seçilir. Yalnızca tekrarı kalan kampanyalar, ilk gönderim bekleyen kampanya varken `turn_no` değerinin 10'a bölündüğü turlarda seçilebilir.
4. **Kişi seçimi:** O kampanyadan 90 ilk gönderim ve zamanı gelmiş 10 tekrar alınır. Dolmayan yeri diğer taraf kullanır, toplam 100'ü geçmez.
5. **Sıra:** `channel_state.next_send_at` tek `UPDATE` ile 1,05 saniye ileri alınır. Kalan bekleme DB saatine göre döner, worker yerel monotonik saatle bekler.
6. **Son kontrol:** Kampanya kanalı kilitlenir. Hâlâ `sending` ise izin, adres ve kural tek sorguda kontrol edilir; uygun olanların adresi ve adı alınır. Uymayanlar `skipped`, kalanlar yeni bir `batch_id` ile `sending` olur. Bu, göndermeden önce toplu olarak kaydedilir.
7. **Çağrı:** Worker sırasına 50 ms'den fazla geç kaldıysa göndermez, satırları `pending` yapar ve yeni sıra alır (kanal iptal edildiyse Kilitler, 3. kural). İstek tek içerik, kişi başına değişkenler ve iki etiket taşır: `delivery_id` ve `batch_id`. Zaman aşımı 10 saniyedir. `Idempotency-Key` başlığı yollanmaz ve yönlendirme izlenmez, çünkü ikisi de HTTP istemcisine POST'u kendiliğinden tekrarlatabilir.
8. **Yazma:** 202 gelirse tek transaction'da satırlar `provider_sent` olur; sayaçlar, bu işin tamamlandığı ve sonraki gönderim işi yazılır. Satır yalnızca hâlâ `sending` veya `unknown` ve `batch_id` aynıysa değişir (donup uyanan işin yanıtı, yerine başlayan iş satırı `unknown` yapmış olsa da geçerlidir); webhook daha önce geldiyse onun yazdığı sonuç korunur. DB hatasında 5 kez artan beklemeyle denenir.

   **Kabul kaydı:** Yanıt gelir gelmez ayrı bir goroutine `operationId` değerini tek komutla `send:{batch_id}` anahtarına yazar. Süre sınırı 100 ms, saklama süresi 24 saattir. Hata loglanır ve sayılır, gönderim beklemez. Düzgün kapanmada goroutine'in bitmesi beklenir.

**Zincirin sonraki işi:**
1. Sıra her zaman şudur: iş `JobCompleteTx` ile bitirilir, **sonra** ayrı bir sorguyla en yakın `next_attempt_at` ve `unknown` satırların en yakın `next_check_at` anı okunur (bekleme yalnızca gönderimi erteler, sorguyu ertelemez; `sending` kalmış satır varsa an şimdidir), sonra sonraki iş `InsertTx` ile eklenir. Bekleyen varsa iş hemen veya o ana açılır, hiç yoksa zincir biter. Zamanı gelmiş iş saat verilmeden eklenir; saat farkı onu River'ın 5 saniyede bir çalışan zamanlayıcısına düşürürdü. Bakış bitirmeden önce yapılırsa o sırada eklenen kişi işsiz kalabilir.
2. Zincir içinde ekleme "zaten var" diye atlanırsa hata sayılır ve rollback yapılır. Transaction hatası her zaman worker'dan döner.
3. İş bitirilmeden önce River satırındaki `attempt` değerinin bu çalıştırmaya ait olduğu kontrol edilir. Değilse worker donmuş ve yerine başkası başlamıştır: mesaj sonuçları yazılır, zincire dokunulmaz. Donup uyanan iş, yerine başlayan iş bitene kadar dönmez; River onun bitişini de aynı iş satırına yazar.
4. **Zinciri uyandır:** Hazırlama, yeni tekrar açan webhook ve 5 saniyelik periyodik iş aynı fonksiyonu kullanır. İş eklenir; atlandıysa ve bekleyen iş `scheduled` ise `JobRetryTx` onu öne çeker. `retryable` işe dokunulmaz.
5. Periyodik iş yalnızca yedektir; bekleyeni olan ama işi olmayan kanalın zincirini yeniden başlatır.

Gönderim işinin zaman aşımı 30 saniye, kurtarma süresi 60 saniyedir; çöken iş yaklaşık 60-95 saniyede yeniden başlar. Hata alan iş 2, 4, 8… saniye, en fazla 30 saniye sonra yeniden denenir (`NextRetry`); gönderim zincirindeki 1. adım çift gönderimi önler.

**Kilitler (D55):**
1. **Sıra:** `webhook_events` → `campaign_channels` → `deliveries` → `campaign_stats` → `address_blocks` → `customer_consents` → `campaigns` → `ai_calls` → `channel_state` → River işleri. Her transaction yalnızca gerekenleri, bu sırayla kilitler. Aynı tablonun satırları primary key sırasıyla kilitlenir. Tek istisna alıcı hazırlamadır: `campaigns` satırını başta kilitler, çünkü kanal satırları henüz yoktur.
2. **Önce kilit, sonra okuma:** Kilit `FOR NO KEY UPDATE` ile alınır, satırlar ve sayılar ardından ayrı sorguyla okunur. Tek sorguda birleşirse kilitten önceki eski veri okunabilir. İzolasyon düzeyi `READ COMMITTED`'dır.
3. **İptal edilen kanalda kimse `pending` olmaz:** 429, 503, kaçırılan sıra, kişiyi gösteren 400 veya "provider'da bulunamadı" sonucu kişiyi `pending` yapacakken kanal `sending` değilse kişi `skipped` (`cancelled`) olur.
4. **Kapanış kontrolü:** Kanalı kilitleyen her transaction en sonda, yapılacak iş kaldı mı diye bakar (Tamamlanma).
5. Webhook olayları `FOR UPDATE SKIP LOCKED` ile alınır; olayların kampanyaları kilitsiz bulunur, çünkü gönderimin kampanyası değişmez.
6. Sayaç yalnızca durumu gerçekten değişen satır kadar değişir.
7. İzin değiştirici ve temizlik de satırları primary key sırasıyla kilitler. Provider ve AI çağrılırken açık transaction yoktur.

### Webhook

`POST /webhooks/{channel}` yalnızca iç ağdan açılır, nginx dışarı vermez.

1. `api` ham gövdenin HMAC-SHA256 imzasını ve zaman damgasını kontrol eder. İmza yanlışsa veya damga 5 dakikadan eskiyse 403 döner. Gövde en fazla 1 MB'tır. JSON bozuksa 400 döner; bilinmeyen alan yok sayılır, tekrar eden alan reddedilir. Dizideki bozuk veya bilinmeyen durumlu tek olay atlanır ve sayılır, kalanlar kaydedilir. İmza sabit sürede karşılaştırılır. Biçim §9'dadır.
2. Tek transaction'da olaylar `ON CONFLICT DO NOTHING` ile `webhook_events` tablosuna ve tek bir unique `webhook.process` işi yazılır. Ardından 200 döner.
3. `worker` işlenmemiş olayları en fazla 1.000'erlik gruplarla alır. Sonuçlar, sayaçlar ve `processed_at` aynı transaction'da yazılır.
4. 5 saniyede bir çalışan periyodik iş, işlenmemiş olay varken işi olmayan durumu düzeltir.
5. İşlenmiş olaylar 7 gün sonra silinir.

**Eşleme:** Olay `delivery_id` etiketiyle bulunur. `delivered` her denemeden kabul edilir ve kesinleşmemiş satırı, `unconfirmed` dahil, `delivered` yapar; tekrar bekleyen kişi de yeniden gönderilmez. Diğer sonuçlar satırı yalnızca `batch_id` satırdakiyle aynıysa değiştirir. STOP ve spam şikâyeti ise hangi denemeden gelirse gelsin izni kapatır, çünkü kişinin isteği denemeye bağlı değildir. Bilinmeyen `delivery_id` loglanır ve işlenmiş sayılır.

| Olay | Sonuç |
|---|---|
| `delivered` | `delivered`; adres kapalıysa açılır |
| `undelivered`, telefona ulaşılamadı (SMS) | Tekrar hakkı varsa `pending` ve `retry`, yoksa `failed` |
| `deferred` (email) | Durum değişmez, beklenir |
| Kalıcı adres hatası | `failed`; adres D45'e göre kapatılır |
| STOP | `skipped`, kanal izni kapanır; izin zaten kapalıysa da `updated_at` yenilenir |
| `spamreport` | Durum değişmez, kanal izni STOP'taki gibi kapanır |
| İçerik reddi | `failed`, neden `content_rejected`; iptal kontrolü yapılır |
| Tanınmayan hata kodu | `failed`, neden `unrecognized_error`; kod loglanır ve metrikte sayılır |

Kanal `sending` değilse ya da gönderim `unconfirmed` olmuşsa yeni tekrar açılmaz, satır `failed` olur.

### Kontrol işi

- Dakikada bir çalışır. SMS'te 5, email'de 15 dakikadır `provider_sent` olan satırları `batch_id` etiketiyle toplu sorar. Aralık her soruda ikiye katlanır, en fazla 1 saattir.
- Gelen sonuç webhook ile aynı kurallardan geçer.
- SMS'te 1 saat, email'de 72 saat sonra hâlâ sonuç yoksa satır `unconfirmed` olur.
- Sorgu hata alırsa sonuç yok sayılmaz, sonraki turda yeniden sorulur. Son süre dolduysa sorgu hata alsa da satır `unconfirmed` olur; yoksa kapalı kalan provider kampanyayı hiç bitirmezdi.
- Aynı iş, başlatmadan 24 saat sonra hâlâ `pending` olan satırları `failed` (`expired`) yapar.

### Hata sınıfları

D21'deki tabloya ek olarak:
- 500, 502 ve 504 belirsiz sayılır, çünkü istek provider'a ulaşmış olabilir.
- **Bekleme:** `retry.Backoff` ikiye katlar, `retry.WithJitter` %25'e kadar (en fazla 15 saniye) ekler, hiç kısaltmaz. Aşağıdaki süreler sapmasızdır.
- **Devre kesici:** Üst üste üçüncü belirsiz yanıtta kanal `unavailable` nedeniyle 10 saniye durur. Süre dolunca tek istek gider; o da belirsizse 20, 40 ve en fazla 60 saniye beklenir. 202 sayacı sıfırlar. Sayaç `channel_state.consecutive_failures` alanıdır, bütün worker'lar için ortaktır ve kanalın diğer hatalarını da sayar. Çöken worker'ın yarım işi sayılmaz. Kanal dururken belirsiz mesajlar provider'a sorulmaya devam eder.
- Kişi hatasında bekleme 5, 10 ve 20 saniyedir (`SCC_RETRY_WAITS`). Kanal doluysa tekrar daha geç yapılabilir. Sapma aynı işte değerlendirilen kişiler için bir kez çekilir; kişi başına çekilseydi 100 kişi tek istek yerine birçok küçük istekle giderdi.
- 503 ve bağlantı hatasında kanal `min(2^consecutive_failures saniye, 60)` kadar bekler. Satırlar `pending` olur, `attempts` artmaz.
- 429'da `Retry-After` yoksa veya okunamıyorsa kanal 5 saniyeden başlayıp ikiye katlanarak en fazla 60 saniye durur. Yeni süre öncekini kısaltamaz. 503'te `Retry-After` varsa kendi beklememizle karşılaştırılır, uzun olan geçerlidir.
- 401 ve 403'te kanal `auth` nedeniyle durur, dakikada bir denenir ve ekranda gösterilir.
- **Tanınmayan toplu hata:** Gövdesi provider'ın hata biçiminde olmayan 400, 3xx ve listede olmayan 4xx kanalı `unavailable` nedeniyle bir dakika durdurur. Satırlar `pending` olur, `attempts` artmaz, kanal iptal edilmez.
- **Sonradan gelen toplu bilinmeyen hata:** Kanalda hiç `delivered` yokken bir batch'in bütün kişileri `unrecognized_error` alırsa ve bekleyen varsa kanal aynı biçimde bir dakika durur. O kişiler `failed` kalır. Yazma kilit sırasına uyar.
- 408 ve tanınmayan her başka sonuç belirsizdir. Yalnızca bağlantı hiç kurulamadıysa mesaj kesin gitmemiştir. 202 gelip gövdesi okunamazsa istek kabul edilmiş sayılır, `operationId` boş kalır.
- Provider'ın hata biçimindeki 400 yanıtında `errors[]` birden çok hata taşıyabilir; `context` (örneğin `$.to[17].address`) hatalı kişiyi gösterir. Bütün hatalar kişi gösteriyorsa o kişiler `failed` olur, diğerleri `pending` durumuna döner ve hakları yanmaz. İstekte olmayan bir sıra numarası tanınmayan hatadır. Hatalardan biri kişi göstermiyorsa kampanyanın o kanalı `request_rejected` nedeniyle iptal edilir ve satırlar `skipped` olur.

### Belirsiz sonuç

1. Yanıtsız kalan veya `sending` durumunda kalıp Valkey'de kabul kaydı bulunmayan satır `unknown` olur. Valkey kapalıysa kayıt yok sayılır.
2. En az 10 saniye sonra provider'a `batch_id` ile sorulur, bulunamazsa 10 saniye sonra bir kez daha.
3. Bulunan kişiler `provider_sent` veya bildirilen sonuç olur. Sorgunun kendisi hata alırsa (404 dahil) veya bütün sayfalar okunamazsa "bulunamadı" sayılmaz, beklenip yeniden sorulur; bekleme en az 10 saniyedir ve geçen süre kadar uzar. `batch_id` içindeki zamandan 1 saat sonra hâlâ yanıt yoksa satır `unconfirmed` olur ve yeniden gönderilmez.
4. Bulunamayan satır hemen denenecek tekrar olur (`pending`, `retry`) ve izin kontrolü dahil zincire yeniden girer. İki tekrardan sonra hâlâ belirsizse `failed`, neden `unknown_outcome`.

### İptal ve bitiş

- **Pazarlamacı:** `cancel` yalnızca `sending` kanalda çalışır ve kanalı `cancelling` yapar. Kanal zaten iptal edildiyse istek hata almaz, güncel durum döner; `completed` ise 409 döner. Geri alınamaz.
- **Sistem:** Kanalda hiç `delivered` yokken bir batch'in bütün kişileri `content_rejected` olursa kanal aynı nedenle `cancelling` olur. Yapılacak iş kalmadıysa iptal edilmez, `completed` olur. Kişiyi göstermeyen 400 de kanalı hemen iptal eder (Hata sınıfları).
- **İptal işi:** Kanalı `cancelling` yapan transaction bir River işi de ekler. İş, kalan `pending` satırları 5.000'erlik transaction'larla `skipped` (`cancelled`) yapar; yarıda kalırsa kaldığı yerden sürer.
- Yoldaki istek durdurulmaz, sonucu normal işlenir. İptal yanıtı döndükten sonra yeni batch ayrılmaz.

**Tamamlanma:** `sending` kanalda `pending`, `sending`, `unknown` satır ve SMS'te ayrıca `provider_sent` satır kalmayınca kanal `completed` olur. `cancelling` kanal, `pending`, `sending` ve `unknown` satır kalmayınca `cancelled` olur; tekrar açılmayacağı için sonuç beklemez. Kanalı kapatan transaction `campaigns` satırını kilitler; açık kanal kalmadıysa kampanya `completed` olur. Sayılar, kanal kilitliyken kesin olan `campaign_stats`'tan okunur.

`deliveries` satırları bitişten 7 gün sonra silinir, sayaçlar kalır.

## 7. Canlı takip

- `api`, ekranı açık olan her kampanyanın durumunu ve `campaign_stats` sayılarını saniyede bir okur ve değiştiyse SSE ile yollar.
- Aynı kampanyayı izleyen bütün sekmeler tek okumayı paylaşır. İzleyen yoksa okuma yapılmaz.
- Üstte kanal başına hedef ve farklı kişi sayısı durur: "3.000 SMS, 5.000 email, 6.200 farklı kişi". Farklı kişi sayısı sabittir, sonuçlarla değişmez.
- SMS ve email ayrı izlenir. Her kanal için ekran: hedef, teslim edilen, sonuç bekleyen, tekrar denenecek, bekleyen, atlanan, başarısız ve doğrulanamayan sayıları; nedenler; kanalın bekleme nedeni ve bitiş anı.
- Sonuç bekleyen sayısı `provider_sent`, `sending` ve `unknown` satırların toplamıdır. Tekrar denenecek sayısı `reason = 'retry'` olan `pending` satırlar, bekleyen sayısı diğer `pending` satırlardır. İptal penceresindeki kalan kişi sayısı bu iki `pending` sayısının toplamıdır.
- Hazırlama bitince durum sayılarının toplamı her an hedefe eşittir. `queued` sırasında sayılar yerine "Alıcılar hazırlanıyor" yazar.
- İlk kez denenecek kimse kalmayınca (`pending` 0) "Gönderiliyor" yazmaz. Tekrar bekleyen varsa başlıkta ve kanalda "Ana gönderim bitti, hata alanlar tekrar denenecek", yoksa sonuç beklendiği yazar. Geçmiş listesi "Ana gönderim bitti" gösterir. Kanal veritabanında `sending` kalır.
- `sending` kanalda **İptal et** düğmesi görünür. İptal edilen kanalda neden yazar; yoldaki mesajların sonucu gelmeye devam eder.
- Tamamlanmış kampanyada sonuç bekleyen varsa ayrıca yazılır ve sayılar güncellenmeye devam eder.

## 8. HTTP API

| Yöntem | Yol | İş |
|---|---|---|
| POST | `/api/campaigns` | İstekten kampanya oluşturur |
| GET | `/api/meta` | Çalışma modu, örnek istekler ve örnek talimatlar |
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
| POST | `/api/campaigns/:id/channels/:channel/cancel` | Gönderimi iptal eder, geri alınamaz |

- `GET /api/campaigns`, son 50 kampanyayı yeniden eskiye sıralar.
- Liste her kampanya için istek, `created_at`, kanallar ve durum döner. Alıcıları hazırlanmışsa kanal başına `target_count` da gelir; taslak için kitle sorgusu çalışmaz.
- Test modunda örnek dışı metin 422 `test_mode_example_only` alır (§5, Test modu).
- Kampanya oluşturma, `content/generate`, iki `revise` ve `acknowledge-unsupported` AI çağrısı başlatabildiği için `Idempotency-Key` ister (§5).
- Başlatılmamış kampanyayı değiştiren her istek `version` taşır, eskiyse 409 döner. İptal isteğinin koşulu kanalın durumudur (§6).
- Kitle değişirse desteklenmeyen koşul onayı sıfırlanır.
- Başkasının kampanyası 404 döner.
- Cookie `HttpOnly` ve `SameSite=Strict`'tir; `GET /api/meta` ve kampanya oluşturma verir. Cookie yoksa liste boş, kampanya 404 döner.
- Değiştiren isteklerde `Origin`, isteğin `Host` değeriyle aynı değilse 403 döner. `Origin` yoksa istek kabul edilir; tarayıcı `POST` ve `PATCH`'te onu hep yollar. nginx `Host` başlığını port dahil olduğu gibi geçirir.
- Bütün başarılı istekler 200 döner.
- İstek metni en fazla 2.000, talimat en fazla 500 karakterdir (Unicode). Boş veya uzun metin 400, 64 KB'tan büyük gövde 413 alır.
- `/livez`, `/readyz` ve `/metrics` web adresinden değil, servislerin kendi yerel portlarından açılır. Komutlar README'dedir.

### `GET /api/campaigns/:id`

```json
{
  "id": "0199…", "prompt": "…", "status": "sending", "version": 7,
  "server_time": "…",
  "rejection_reason": null,
  "failure": null,
  "generation": {"id": "0199…", "kind": "content", "status": "running", "run": 1, "restarted": false, "error": null},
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
        "status": "cancelling", "target": 3000,
        "counts": {"delivered": 612, "awaiting": 88, "pending": 2063, "retry": 9, "skipped": 14, "failed": 214, "unconfirmed": 0},
        "reasons": [{"status": "failed", "reason": "content_rejected", "count": 200}],
        "wait": null, "next_retry_at": "…",
        "cancel_reason": "content_rejected"
      }
    }
  ]
}
```

- `generation` süren üretimdir; süren yoksa sonuncusudur. `kind`: `rule`, `content`, `audience_revision`, `sms_revision`, `email_revision`. `status` değerleri `ai_calls` ile aynıdır. `run`, `runs` değeridir; ilk çalıştırmadan önce 0'dır. `restarted`, son denemenin ilk çalıştırması yarıda kaldıysa `true`'dur.
- `failure`: `{"stage": "rule" | "expansion", "code": "…"}`. `wait`: `{"reason": "rate_limited" | "unavailable" | "auth", "until": "…"}`. `next_retry_at`: tekrar bekleyenlerden ilkinin deneneceği an; ekran geri sayım gösterir.
- `delivery` başlatmadan önce, `content` metin yokken `null`'dır. `failure`, `wait`, `next_retry_at` ve `cancel_reason` yalnızca geçerliyken doludur. `delivery.status`: `sending`, `cancelling`, `cancelled`, `completed`.
- Email'in `content` alanları: `subject`, `heading`, `paragraphs`, `button_text`, `button_url`, `opt_out_text`, `issues`. `issues[].severity`: `error` başlatmayı engeller, `warning` engellemez.
- `issues[].code`: `too_long`, `empty`, `unknown_variable`, `link_not_allowed` hatadır; `discount_changed` uyarıdır. `blocked[].reason`: `landline`, `invalid_format`, `unknown_number`, `mailbox_not_found`. Ekran bilmediği kodda genel bir açıklama gösterir.
- `delivery.reasons[].reason`, duruma göre:
  - `skipped`: `consent_revoked`, `rule_mismatch`, `address_blocked`, `cancelled`
  - `failed`: `landline`, `invalid_format`, `unknown_number`, `mailbox_not_found`, `mailbox_full`, `unreachable`, `content_rejected`, `recipient_rejected`, `unrecognized_error`, `unresolved_variable`, `unknown_outcome`, `expired`
  - `unconfirmed`: `no_result`
- `cancel_reason`: pazarlamacı iptal ettiyse `user`, sistem iptal ettiyse `content_rejected` veya `request_rejected`.
- Yedi sayıyı backend hazır verir, toplamları her yanıtta `target` değerine eşittir; ekran gönderim durumlarını toplamaz. Neden kodlarının Türkçesi ekrandadır, bilinmeyen kodlar "Diğer nedenler" altında toplanır.
- Gövdeler: `cancel` `{}`; `retry` `{"run": 2}` (ekranda görülen numara, eskiyse 409 `stale_version`); kampanya oluşturma `{"prompt"}`; `revise` `{"version", "instruction"}`; `content/generate`, `acknowledge-unsupported` ve `launch` `{"version"}`; `channels` `{"version", "channels"}`; `audience` `{"version", "include_blocked"}`.
- Elle düzenleme `version` ile yalnızca yazılabilen alanları taşır ve hepsi zorunludur. SMS: `text`. Email: `subject`, `heading`, `paragraphs`, `button_text`.
- Kampanyayı değiştiren her istek, commit'ten sonraki tam durumu döner.
- `unsupported`, desteklenmeyen koşulların Türkçe metinlerinin listesidir.
- `server_time`, durumun veritabanından okunduğu andır (DB saati). Geri sayımı bilgisayarın yanlış saatinden korur; ekran, gösterdiğinden eski `server_time` taşıyan durumu atar. Tek başına değişmesi `state` olayı yollatmaz.

### `GET /api/campaigns` ve `GET /api/meta`

- Liste öğesi: `id`, `prompt`, `status`, `created_at`, `channels` (`channel` ve `target`; taslakta `target` `null`'dır), `first_attempts_done` (kampanya `sending` iken yalnızca sonuç veya tekrar bekleniyorsa `true`).
- Meta: `mode` (`test` veya `live`), `example_prompts` (`title`, `text`), `example_instructions` (`audience`, `sms`, `email`; her biri metin listesi).

### Hata yanıtları

Gövde: `{"code": "…"}`; 500'de ayrıca `trace_id` bulunur. Fiber'ın kendi hataları da bu biçimdedir. İç hata metni dönmez.

| HTTP | Kodlar |
|---|---|
| 400 | `invalid_request` |
| 403 | `forbidden` (`Origin` yanlış) |
| 404 | `not_found` |
| 409 | `generation_in_progress`, `stale_version`, `already_launched`, `not_editable`, `channel_state_changed`, `invalid_key` |
| 422 | `test_mode_example_only`, `not_launchable` |
| 413 | `too_large` |
| 429 | `rate_limited` |
| 500 | `internal` |

- `not_editable`: `rejected` veya `failed` kampanya değiştirilmek istendi. `not_launchable`: metin hatalı, kitle 0 veya koşul onaylanmamış.
- Birden çok neden varsa sıra `already_launched`, `not_editable`, `generation_in_progress`, `stale_version`'dır, çünkü ekran `stale_version` alınca değişikliği bir kez yeniden yollar.
- Koşullu `UPDATE` satır değiştirmezse kampanya bir kez okunur ve aynı `domain` kontrolü nedeni bulur; kontrol temizse `stale_version` döner. Yazma tekrarlanmaz.
- Ekran 409 alınca güncel durumu ister.

### SSE olayları

| Olay | `id` | İçerik |
|---|---|---|
| `state` | Yok | `GET /api/campaigns/:id` ile aynı tam durum. Her bağlantının ilk olayıdır, sonra her değişiklikte gelir |
| `draft` | `{üretim}.{çalıştırma}.{Valkey kayıt ID'si}` | `run`, `field`, `delta` ve `replay`. `replay`, bağlantı açılırken gönderilen eski parçalarda `true`'dur; ekran bunları harf harf oynatmadan gösterir. `field`: `sms.text`, `email.subject`, `email.heading`, `email.paragraphs.N`, `email.button_text` |
| `draft_reset` | Yok | Ekrandaki taslağı siler; `run` ve `restarted` taşır. `restarted` `true` ise ekran yazımın baştan başladığını yazar |
| `ping` | Yok | 15 saniyede bir. Yorum satırı değil olaydır, çünkü JavaScript yorum satırını göremez |

- `state` olayından sonra süren üretim varsa taslak gelir. `Last-Event-ID` süren üretimin süren çalıştırmasına aitse yalnızca sonraki parçalar gider. Başlık yoksa, eski çalıştırmaya aitse veya kayıt bulunamıyorsa önce `draft_reset`, sonra taslağın tamamı gider.
- `state`, `ping` ve `draft_reset` olaylarının kimliği yoktur; devam noktasını bozmazlar.
- `state` üretimin bittiğini söyledikten sonra o üretimin taslağı yollanmaz.
- Yeni bağlantının ilk `state` olayı, bir saniyeden yeni ortak okuma varsa odur, yoksa taze okumadır.
- Kampanya 10 saniye boyunca Postgres'ten okunamazsa `api` onun akışlarını kapatır; tek bir hatalı okuma akışı kapatmaz.
- Her yazmanın süresi 10 saniyedir; okumayan istemcinin akışı kapanır. Kimlik başına en fazla 20 akış açılır, fazlası 429 alır.
- Sunucu kopan tarayıcıyı ancak yazınca fark eder. Bu yüzden 2 saniyede bir yorum satırı da yollar; yoksa kapanan sekme 20 akışlık hakkı bir sonraki `ping`'e kadar tutardı. Ekran bu satırları görmez. İstek timeout'u bu yola uygulanmaz.
- Ekranın yeniden bağlanma, sekme ve cache kuralları D52'dedir.

## 9. Mock provider

Davranışı Twilio'yu örnek alır (D42), birebir kopyası değildir. Uygulamanın Go tiplerini kullanmaz (D59).

| Yol | Davranış |
|---|---|
| `POST /v1/{channel}/messages` | Gönderim isteği. 202 ve `{"operationId": "…"}` döner |
| `GET /v1/{channel}/messages?batch_id=&page_size=&page_token=` | O batch'te kabul edilen kişilerin durumu |
| `POST /admin/scenario`, `DELETE /admin/scenario` | Testler için davranışı belirler, sıfırlar |
| `PUT /admin/plan`, `GET /admin/plan`, `DELETE /admin/plan` | Senaryo koşusunun arıza planı: yükler, durumunu verir, siler (§14) |
| `POST /admin/plan/release` | Bekletilen isteği bırakır |
| `GET /admin/campaign/{id}` | Yalnızca o kampanyanın kabulleri ve son durumları; telefon, email ve metin yerine adresin özeti (hash) |
| `GET /admin/received` | Kabul edilen ve gerçekten "teslim edilen" mesajları, değişkenleri yerleştirilmiş haliyle verir |

### Sözleşme

`/v1` istekleri `Authorization: Bearer` taşır. `{channel}`: `sms` veya `email`.

**Gönderim:**

```json
{
  "content": {"text": "…"},
  "to": [{"address": "+90…", "variables": {"first_name": "Ayşe"}, "tags": {"delivery_id": "…", "batch_id": "…", "campaign_id": "…"}}]
}
```

Etiketler webhook ve sorgu yanıtında aynen geri gelir. `campaign_id`, provider'ın bir kampanyanın kabullerini ayırabilmesi içindir; uygulama onu geri okumaz.

Email'de `content`, `subject` ve `html` alanlarını taşır. Provider `{{…}}` yerine değişkeni olduğu gibi koyar; bu yüzden email değişkenlerini uygulama HTML kaçışıyla yollar.

**Hata:** `{"errors": [{"code": 21614, "message": "…", "context": "$.to[17].address"}]}`. `context` boş olabilir.

**Sorgu yanıtı:** `{"messages": [{"tags": {…}, "status": "…", "error_code": null}], "pagination": {"next": null}}`. Sonucu olmayan kişinin durumu `queued` veya `sent`'tir. Sayfa varsayılan 50, en fazla 1.000 kişidir; uygulama 1.000 ister ve `next` boş olana kadar okur.

**Webhook:**

```json
[{"event_id": "…", "occurred_at": "…", "status": "undelivered", "error_code": "30003", "to": "+90…", "tags": {"delivery_id": "…", "batch_id": "…"}}]
```

`status`: `delivered`, `undelivered`, `failed`, `deferred`, `spamreport`. `error_code` metindir, çünkü email kodları `5.1.1` gibidir. `X-Provider-Timestamp` (Unix saniyesi) ve `X-Provider-Signature` başlıkları gelir. İmza, `timestamp + "." + ham gövde` üzerinden HMAC-SHA256'dır (hex). Her yeniden deneme yeni zamanla imzalanır.

### Senaryo

```json
{
  "channel": "sms",
  "responses": [{"status": 429, "retry_after": "30"}, {"status": 202, "no_reply": true}, {"status": 400, "body": "<html>…"}],
  "outcomes": [{"address": "+90…", "error_code": "30003", "times": 2}],
  "queries": {"max_page_size": 50, "responses": [{"status": 200}, {"status": 503}]},
  "webhooks": {"delay_ms": 500, "duplicate": true, "shuffle": true, "drop": false}
}
```

- `responses` sırayla birer kez kullanılır, bitince normal davranış sürer. `outcomes` içinde adres yoksa kural herkese uygulanır.
- `queries` yalnızca `batch_id` sorgusunu etkiler: `max_page_size` istenen sayfa boyutunu düşürür, `responses` sorgu isteklerine sırayla uygulanır (200 normal yanıttır). Böylece ikinci sayfanın hata alması denenebilir.
- Kanalda senaryo varken rastgele hatalar kapalıdır.

### Davranış

- Durum bellektedir. Sorulan batch kayıtlı değilse ve `batch_id` içindeki zaman mock'un açılışından eskiyse boş liste değil 503 döner.
- Kanal başına kayan 1 saniyelik pencerede 100 alıcı sınırını kendisi uygular.
- Sonuçları imzalı webhook ile, etiketleri geri yollayarak bildirir. SMS webhook'u 5xx yanıtında yeniden denenmez, email webhook'u uzayan aralıklarla yeniden denenir.
- Rastgele hata, gecikme ve 429 oranları ayardan gelir. `Retry-After` sırayla saniye ve HTTP tarihi olarak döner.
- **İstek hataları:** 429, 503, 500, 401, kişiyi gösteren ve göstermeyen 400, kabul edip yanıt vermeme.
- **Kişi sonuçları:** teslim, telefon kapalı (30003), numara bilinmiyor (30005), sabit hat (30006), spam filtresi (30007), STOP (21610), var olmayan email, geciken email, spam şikâyeti.
- **Webhook sorunları:** geç, çift, sırasız ve hiç gelmeyen.
- Kalıcı adres hataları adrese göre sabittir: sabit hat her zaman sabit hattır. Rastgele olsaydı her kampanya sağlam adresleri kapatır ve hazır kitleler erirdi.
- `/admin` ayrı porttadır (`SCC_ADMIN_ADDR`, 8091) ve yalnızca iç ağdan erişilir. `/v1` 8090'dadır.

## 10. Seed

- 10.000 müşteri, sabit rastgelelik anahtarı, kurulum anına göre tarihler.
- D25'teki kitleler tam sayıyla üretilir; örnek istekler arayüzde tıklanabilir ve yalnızca kutuyu doldurur.
- Pencereli kurallar için olaylar pencere sınırından en az 7 gün uzağa yerleştirilir; kitleler kurulumdan sonraki hafta boyunca değişmez.
- İzin değiştirici varsayılan olarak 5 saniyede 10 rastgele müşterinin iznini tersine çevirir ve 2 dakika sonra eski haline döndürür. Aynı anda en fazla yaklaşık 240 müşteri değişiktir. Geri alma, 2 dakika sonrasına kurulmuş bir River işidir ve değişiklikle aynı transaction'da yazılır; izni yalnızca `updated_at` hâlâ kendi yazdığı değerse geri alır. Böylece araya giren STOP korunur. Ayarla kapanır. River'ın periyodik işi olduğu için birden çok worker'da tek kopya çalışır.

## 11. Gözlemlenebilirlik

### Kampanyanın hikâyesi

`campaign_id` kampanyayla ilgili her span ve logda bulunur; ekranın adresindeki kimliktir. Grafana'daki **Kampanya** sayfası bu kimliği alır ve şunları gösterir:

1. **Zaman çizelgesi:** Kampanyanın olayları sırasıyla (loglardan): `created`, `rule_ready`, `content_ready`, `generation_failed`, `launched`, `recipients_prepared`, `channel_paused`, `channel_cancelled`, `channel_completed`, `completed`, `failed`.
2. **AI denemeleri:** Tür, deneme numarası, sonuç, hata kodu, süre, token ve maliyet.
3. **Batch'ler:** Her biri bir satır: kanal, saat, seçilen, atlanan, kabul edilen, başarısız ve sıraya dönen kişi sayısı, provider'ın yanıtı ve süresi.
4. **Sonuçlar:** Webhook ve kontrol işinin batch başına yazdığı teslim ve hata sayıları.
5. **Hatalar:** Kampanyanın hatalı span'leri ve `warn` ile `error` logları.

Satırdan ilgili ize gidilir. Tempo araması varsayılan olarak 20 iz döner; sayfa sınırı 500 yapar. Tempo iz başına en çok 100 span döner; batch ve sonuç kayıtları ayrı izlerde olduğu için bu sınıra takılmaz.

`channel_paused`, duran kanalda gönderimi süren her kampanyanın çizelgesine yazılır; kampanyadan bağımsız `channel paused` logu bir kez yazılır. İkisi de nedeni (`reason`), provider'ın yaptığını (`cause`: `rate_limited`, `unavailable`, devre kesicide `unknown`), kaçıncı hata olduğunu, beklemeyi ve içindeki sapmayı taşır. `delivery.results`, telefonu kapalı kişiler için sıradaki denemeyi ve beklemesini taşır. **Sistem** sayfası metrikleri gösterir. İki sayfa da `deploy/grafana` klasöründedir; `docker compose up` onları kendiliğinden yükler, ekrandan değiştirilemezler.

### İzler

| İz | Kapsadığı |
|---|---|
| İstek | HTTP isteği → use case → River işi → AI denemeleri veya alıcı hazırlama |
| Batch | Kimliği `batch_id`'dir. Son kontrol, sıra bekleme, provider çağrısı, kayıt. Onu açan işe link verir |
| Webhook ve kontrol işi | Kendi izi. Her batch için `campaign_id` taşıyan ayrı bir span, batch izine link |

- **Span açılan adımlar:** her use case ve içindeki anlamlı adımlar: `ai.call` (deneme başına), `rule.validate`, `audience.count`, `recipients.prepare`, `delivery.batch`, `delivery.check`, `provider.send`, `provider.lookup`, `delivery.results`, `channel.cancel`. Başarısız deneme hata durumuyla ve hata koduyla görünür; tekrar edilen AI çağrısı ayrı span'dir.
- SQL, Valkey ve HTTP span'lerini kütüphaneler açar.
- **İzi yalnızca** HTTP isteği, gerçek iş ve batch başlatır. Sahipsiz SQL, Valkey ve iş ekleme ile periyodik işler iz açmaz. Periyodik iş yapacak bir şey bulursa kendi izini açar. Örnekleme yapılmaz.
- AI metninin parçaları 50 ms'de bir birleştirilip Valkey'e yazılır, bu yazmalar span açmaz. `ai.call` modeli, token'ı, maliyeti, ilk metnin gelme süresini ve bitiş nedenini taşır; istek ve yanıt metnini taşımaz.

### Loglar

- HTTP isteği, gönderim turu ve kampanya olayı başına bir `info` satırı. Kişi başına log yoktur. `/livez`, `/readyz`, `/metrics` ve `ping` loglanmaz.
- Loglar stdout'a ve OTLP'ye gider. `otel-lgtm` kapalıysa kayıt atılır, uygulama beklemez.
- `campaign_id`, `generation_id`, `channel`, `batch_id` ve `job_id` context'e bir kez eklenir, alt span'lere ve loglara kendiliğinden geçer.

### Metrikler

- Metrikler: kanal ve nedene göre gönderim, retry, 429, belirsiz sonuç, sonuç bekleyen gönderim, doğrulanamayan gönderim, webhook gecikmesi, çift ve reddedilen webhook, kontrol işinin bulduğu sonuç, nedenine göre iptal edilen kanal, kapatılan adres, olası çift gönderim, kurtarılan iş, yeniden başlatılan zincir, bekleyen satır, en eski bekleyen River işinin yaşı, provider süresi, AI çağrısı, token ve maliyet, çökme sonrası yeniden çağrılan veya kayıtlı yanıttan kurtarılan üretim, Valkey hatası, kabul kaydından kurtarılan gönderim.
- Adlar `scc_` ile başlar. Etiketler yalnızca sayısı belli değerlerdir: kanal, durum, neden, hata sınıfı, AI işlem türü, model. Kimlikler ve ham provider kodu etiket olmaz; tanınmayan kod `unrecognized` olur, kendisi loga yazılır.
- Tek ölçüm OTLP'ye ve `/metrics`'e gider. Grafana `/metrics`'i ayrıca toplamaz. Her süreç `service.instance.id` taşır; yoksa iki worker'ın sayıları birbirinin üzerine yazılır.
- Sayaçlar açılışta 0 ile yazılır, böylece `/metrics` henüz olmamış olayları da listeler.
- Veritabanından okunan sayıları (bekleyen satır, en eski iş, kanalın duraklama bitişi `scc_channel_paused_until_seconds` ve üst üste hatası `scc_channel_failures`) yalnızca `api` verir ve 5 saniyede bir okur. Metrikler de 5 saniyede bir gönderilir: 10 saniyelik duraklama daha seyrek ölçümde görünmezdi.
- Sayaçlar commit'ten sonra artar; kesin sayı `campaign_stats` tablosundadır.

### Kişisel veri

- Loglara, span'lere ve metriklere prompt, talimat, AI metni, isim, telefon, email ve istemci IP'si yazılmaz.
- SQL parametreleri ve Valkey komut içeriği kapalı tutulur. Loga struct verilmez, alanlar tek tek yazılır.

## 12. Testler

- `make test`: linter, backend, arayüz ve uçtan uca testler birlikte. Hedef en çok 5 dakika. Yalnızca Docker gerekir, API key gerekmez.
- `make test-go` ve `make test-web`: Go testleri `golang` container'ında `-race` ile, arayüz testleri `node` container'ında jsdom ile koşar. Açılan container, ağ ve volume'lar silinir; derleme önbelleği repodaki `.cache/` klasöründedir ve git'e girmez.
- `make test-e2e`: dört ayrı `docker compose` projesi açar, uçtan uca Go testlerini gruplar halinde aynı anda koşar ve açtıklarını siler. Yalnızca Docker gerekir, tarayıcı kullanılmaz. Gruplar tek başına da çalışır: `make test-e2e-outage`, `make test-e2e-clock`, `make test-e2e-dashboard`, `make test-e2e-rest`.
- `make eval`: gerçek LLM, 40 örnek (`backend/internal/test/eval_cases_test.go`). API key ister, tahmini maliyeti yazar ve onay bekler; `ONAY=e` onayı baştan verir, `MODEL` modeli seçer. Örnekler uygulamanın kendi use case'lerinden geçer: düzeltme çağrısı, kontroller ve 5 $ harcama sınırı ölçüme dahildir. AI yanıt vermezse örnek başarısız sayılır. Aynı kod `make test` içinde sahte Claude sunucusuyla sınanır.

| Tür | Neyi kanıtlar | Dış servis |
|---|---|---|
| Domain | Geçişler, kural ve metin kontrolü, hata sınıfları | Yok |
| Use case | AI tekrarı, hata yolları, AI çağrı sayısı | AI ve saat taklidi; veritabanı gerekiyorsa gerçeği |
| Entegrasyon | SQL, kilit, tekillik, River zinciri, SSE, webhook | Gerçek Postgres ve Valkey, mock provider |
| Süreç | Öldürme, SIGTERM, 5 worker ile limit | Ayrı süreç olarak gerçek worker |
| Uçtan uca (`make test-e2e`) | Oluşturma, başlatma, canlı yayın, dashboard, saat atlaması ve gerçek ayarla üç senaryo koşusu (§14) | `docker compose`, HTTP ve SSE konuşan Go testi |

- **Veritabanı:** Paket başına bir Postgres container'ı; migration'lı ve seed'li iki şablon. Her test birinin kopyasını alır. Valkey'i kapatan test kendi container'ını açar.
- **Yarış:** Test satırı kilitler, işleri başlatır, `pg_blocking_pids` ile hepsinin beklediğini görür ve kilidi bırakır. `time.Sleep` ile bekleme yoktur; koşul yoklanır.
- **Çökme:** Worker, test programının ikinci süreç olarak açılmasıdır. Kilit veya bekletilen provider yanıtı onu istenen anda durdurur, sonra süreç öldürülür.
- **Süreler** değer olarak verilir. Dakikalar süren tekrarlarda satırın zamanı geçmişe alınır.
- **Gönderim testlerinin ortak sonu:** sayaçların toplamı satır sayısına eşittir; açık kanalın işi vardır; kimse izin verilenden fazla mesaj almamıştır; izni kapalı kişiye istek gitmemiştir.
- **Elle denenenler:** Yerleşim (taşma, telefona sığma, kaydırma) ve tarayıcı bağlantı sınırı otomatik sınanmaz. Kriterin yanına test adı yerine denenen genişlik ve tarih yazılır.
- **Bilerek bozma:** Kanal kilidi, tekil anahtar, son izin kontrolü, `batch_id` koşulu ve saniyede 100 limiti birer kez kaldırılır; düşen testin adı ticket'a yazılır.

DECISIONS.md D28'deki durumlara ek olarak kanıtlanacaklar:
- Eşzamanlı iki başlatma isteğinden yalnızca biri başarılı olur.
- Eşzamanlı AI istekleri günlük tavanı aşamaz.
- Kural değerindeki SQL parçası parametre olarak kalır.
- Hazırlama yarıda kesilip tekrarlanınca kimse eksik kalmaz.
- Sayaçların toplamı her zaman `deliveries` satır sayısına eşittir.
- Açık (`sending` veya `cancelling`) kanalda her zaman yapılacak iş vardır. Tek sorgu, her eşzamanlılık testinin sonunda çalışır.
- Son iki sonuç aynı anda işlenince kanal ve kampanya kapanır.
- Aynı anda başlatılan 20 kampanya 3 worker ile biter: turlar sırayla alınır, istekler karışmaz, kimse iki mesaj almaz.

## 13. Bilinçli olarak yapılmayanlar

İleri tarihli gönderim, başlatılmış kampanyanın metnini değiştirme, müşteri ekranı, kampanyalar arası tekrar kontrolü, birden çok `api` kopyası, gelen SMS'i işleme (STOP bilgisi provider'dan gelir), kullanıcı grubu başına template, HTTPS sonlandırma.

## 14. Senaryo modu

Kararlar D63-D67'dedir. Bu bölüm ne yapılacağını, [ADR 0036](adr/0036-senaryo-modu.md) neyin elendiğini anlatır.

### Arızalar ve sözleri

Süre sözleri son arıza bitince başlar. "Hiç durmaz" sözleri yalnızca arıza tek başınayken aranır.

| Arıza | Söz |
|---|---|
| 429 | Kimse bu yüzden `failed` olmaz, kanal provider'ın istediği süre kadar bekler. `Retry-After` sırayla saniye ve tarih olarak gelir, ikisi ayrı sayılır |
| 503, 500, ulaşılamama | Kimse bu yüzden `failed` olmaz. Kesinti bitince gönderim en geç 100 saniyede sürer |
| 401, anlaşılmayan ret | Kimse `failed` olmaz, kanal iptal edilmez. Ekran nedenini yazar, düzelince en geç 100 saniyede sürer |
| Alıp yanıt vermeme, kabul edip bağlantıyı koparma | Mesaj provider'a sorularak bulunur, yeniden gönderilmez |
| Çok geç işleme | Aynı mesaj bir kişiye aynı kanaldan en fazla 3 kez gider (ilk gönderim ve 2 tekrar). 2 ve 3 bilinen sınırdır. SMS ve email ayrı sayılır |
| Bazı kişileri reddetme | Yalnızca o kişiler `failed` olur |
| Kampanyayı reddetme, metnin herkeste reddi | Yalnızca o kanal iptal olur, ekran nedenini yazar, diğer kanal sürer |
| Telefon kapalı | En fazla 3 tekrar, aralıklarına uyulur, diğerleri beklemez |
| Sabit hat | Tekrar yok, adres kapatılır |
| STOP, spam şikâyeti | O kanalın izni kapanır, kişiye yeni mesaj gitmez |
| Tanınmayan hata | Bütün batch'te görülürse kanal bir dakika bekler |
| Webhook geç, çift, sırasız | Her sonuç bir kez sayılır |
| Webhook hiç gelmiyor | Sonuç provider'a sorularak bulunur, yeniden gönderilmez |
| `worker` ölümü (1-3) | İki kanal da son ölümden veya dönüşten sonra en geç 2,5 dakikada sürer; yarım batch kaybolmaz, yinelenmez |
| `api` ölümü | Gönderim hiç durmaz, kaçan webhook'ların sonucu bulunur, ekran kendisi bağlanır |
| Valkey ölümü | Gönderim hiç durmaz |
| Postgres ölümü | Dönünce en geç 2,5 dakikada gönderim sürer |
| İptal | Yoldaki istek dışında yeni mesaj gitmez, bekleyenler `skipped` olur |
| İzin kapanması | Son kontrolden önce kapanan izin mesajı durdurur |
| Onayın tekrar gelmesi | Aynı başlatma isteği aynı anda iki kez, seçilen saniyede bir kez daha gelir. Kampanyayı yalnızca biri başlatır, diğerleri 409 alır |
| AI hatası | Bir kez kendiliğinden denenir, sonra hata görünür, **Tekrar dene** ile tamamlanır |
| AI yanıt vermiyor | 105 saniyede hata görünür, çağrı kendiliğinden tekrarlanmaz, **Tekrar dene** ile tamamlanır |
| AI bozuk yanıt | Tek düzeltme çağrısıyla kendiliğinden düzelir |
| AI yazarken `worker` ölümü | Üretim en geç 3 dakikada yeniden başlar, AI en fazla bir kez daha çağrılır |

**Ortak sözler** D63'tedir. AI koşusu mesaj göndermez, kampanya hazır olunca biter; ortak sözler yerine "Kampanya hazır hale gelir" ve "Gereksiz ücretli çağrı yapılmaz" denetlenir.

**Süreler:** Süreç ölümü ve provider arızası 30 saniye, 1 veya 5 dakika sürer. Kişi arızası süreye değil sayıya bağlıdır: sabit hat, STOP ve spam 10, telefon kapalı 100 kişi (50'si ilk tekrarda açılır). Kişi başına tek arıza verilir.

**Birlikte seçilemeyenler:**
- Aynı kanalda ve anda "ulaşılamama" ile bir provider yanıtı.
- Aynı kanalda, kanalı kapatan iki arıza.
- Aynı kanalda "webhook hiç gelmiyor" ile diğer webhook arızaları. "Sırasız" yalnızca email'dedir.
- AI arızası ile gönderim arızası. AI arızası süreç ölümleriyle birleşebilir.
- Aynı kanalda, kabulü engelleyen arıza sürerken 3. veya 4. ölüm anı.
- Postgres kapalıyken, işi yapanı hedefleyen `worker` ölümü. Üçünü birden öldürmek serbesttir.
- Aynı anda süren iki `worker` ölümü, AI yazarken `worker` ölümü ile başka bir `worker` ölümü, iki AI arızası.

İzin verilmeyen seçim 422 ve şu kodlardan birini alır: `too_many_faults`, `unknown_fault`, `fault_not_on_channel`, `duration_not_allowed`, `start_not_allowed`, `moment_not_allowed`, `count_not_allowed`, `same_fault_twice`, `unreachable_with_answer`, `channel_closed_twice`, `webhook_lost_with_other`, `workers_killed_twice`, `moment_needs_acceptance`, `moment_needs_postgres`, `ai_faults_twice`, `ai_with_sending`.

### Koşular

AI koşuları dışında her koşu 3.000 SMS ve 5.000 email gönderir. "Hepsini çalıştır" aşağıdaki 25 koşudur; kısa olanlar önce gelir, ✗ veya "denenmedi" çıkınca sıradakine geçilir. Durdurmak kalanları da iptal eder. Ölen `runner` kaldığı koşudan sürdürür. Başka kampanya sürüyorsa sıra bekler.

| Koşu | Arızalar |
|---|---|
| AI hatası; AI yanıt vermiyor; AI bozuk yanıt; AI yazarken `worker` ölümü | Dört ayrı koşu |
| Yarım iş, kayıt da yok | Önce Valkey, sonra 4. anda `worker` |
| Kesintide ölen worker | SMS'te 503 sürerken, email gönderen `worker` (3. an) ve bir `worker` daha |
| Sonuçları kaçıran `api` | `api` 5 dakika yok |
| Her şey kapandı | Postgres ve 3 `worker` |
| Kararsız provider | 429, 503 ve 500 sırayla |
| Yarıda kalan iptal | İptal sürerken `worker` |
| Kötü gün | 429, çift ve sırasız webhook, 2 `worker`, Valkey |
| Zor alıcılar | Telefon kapalı, sabit hat, STOP, spam, bazı kişileri reddetme, tanınmayan hata, izin kapanması |
| Kapalı kapı | Sırayla ulaşılamama, 401, anlaşılmayan ret |
| Sessiz provider | Alıp yanıt vermeme; SMS'te webhook hiç gelmez, email'de geç gelir |
| Reddedilen kampanya | Yalnızca SMS'te kampanyayı reddetme |
| Reddedilen metin | Yalnızca email'de metnin herkeste reddi |
| Geç kalan istek | Çok geç işleme |
| Valkey ölümü | Tek başına |
| Aynı onay iki kez geliyor | Onayın tekrar gelmesi |
| Birden çok worker, biri ölüyor | SMS'te 3. anda `worker` |
| Onaydan sonra kapanan izin | İki kanalda izin kapanması |
| 429 ve Retry-After | İki kanalda 429; başlık sırayla saniye ve tarih |
| Provider hatası ve gecikme | SMS'te 500, email'de 503, ikisinde de geç webhook |
| Kabul edip kopan bağlantı | İki kanalda kabul edip bağlantıyı koparma |
| Temel arızaların hepsi birden | Bu altı koşunun arızaları tek koşuda |

Son yedi koşu case metninin adıyla istediği durumlardır; ekrandaki listede en üstte durur.

Hiçbir koşuda yer almayan arıza `make test`'i düşürür. 30 saniyelik `api` ölümü yalnızca `make test-e2e` içindir, ekranda görünmez.

### Koşunun akışı

1. **Kontrol:** Hazırlanan, gönderilen veya AI'ı çalışan başka kampanya varsa koşu başlamaz. Tamamlanmış ama sonuç bekleyen kampanya engel değildir.
2. **Kampanya** normal API ile, koşuyu başlatan tarayıcının kimliğiyle açılır ve başlatılır. `runner` kimliği kaydetmez ve loglamaz; yeniden açılınca `campaigns.owner_id`'den okur.
3. **Arızalar** planlanan anda verilir. Her adımdan önce "yapılacak", sonra "yapıldı" yazılır. Yarım kalan adım gerçek duruma bakılarak tamamlanır: süreç ölümünde Docker'daki son ölüm saati, provider arızasında planın kimliği. Anlaşılamayan durum "denenmedi" olur.
4. **Bitiş:** Bütün gönderimler son durumdadır, provider'da bekleyen istek ve webhook, `webhook_events` içinde işlenmemiş olay yoktur. Postgres, provider sustuktan sonra bir kez daha okunur; izinler de hükümden hemen önce yeniden okunur. Bu, son arızadan (yakalanamadıysa vazgeçilen andan) 8 dakika sonra hâlâ sağlanmadıysa kanıt okunur, eksik sözler ✗ olur, plan silinir, servisler açılır, kampanya iptal edilir.
5. **Durdurma:** Plan silinir, kapalı servisler açılır, kampanya iptal edilir. Söz denetlenmez.

Provider koşu sürerken yeniden başlarsa (açılış kimliği değişir) koşu durur, kanıtı kaybolan sözler "denenmedi" olur.

### `worker`'ın ölüm anı

| An | Nasıl tutulur | Ölümden sonraki izi |
|---|---|---|
| 1. Kişiler seçildi, istek çıkmadı | `runner` kendi `campaign_channels` satırını kilitler | Bu turdan `sending` satırı ve provider'a gelen istek yok |
| 2. İstek yolda, kabul edilmedi | Provider kabul etmeden bekletir | Satırlar `sending`, provider isteği aldı, kabul etmedi |
| 3. Kabul edildi, yanıt gelmedi (varsayılan) | Provider kabul edip bekletir | Satırlar `sending`, mesaj provider'da |
| 4. Yanıt geldi, yazılmadı | Önce provider bekletir, sonra satır kilitlenir, sonra yanıt bırakılır | Satırlar `sending`, mesaj provider'da, kabul kaydı Valkey'de (açıksa) |

- İptal sürerken ölüm 1. andaki kilidi kullanır. Kilidi Postgres en geç 5 saniyede keser; provider bekletmesi istemcinin 10 saniyesinden kısadır.
- **İsabet:** River işi `running` kalmıştır, `attempted_by`'ın son elemanı ölen `worker`'dır ve tablodaki iz vardır. 1. anda ayrıca `runner`'ın kilidini bekleyen bir bağlantı aranır. An bir dakikada yakalanamazsa kimse öldürülmez, söz "denenmedi" (`moment_missed`) olur.
- Önce işi yapan ölür. İki `worker` seçildiyse ikincisi River lideridir; lider zaten işi yapansa kalan herhangi biri.

### Provider planı

`PUT /admin/plan` bütün arızaları tek seferde alır: plan kimliği, son saat ve her arıza için kimlik, kanal, tür, başlangıç ve bitiş. Son planla aynı kimliği taşıyan plan, o plan bitmiş veya silinmiş olsa da hiçbir şeyi değiştirmez. Başka kimlikli plan eskisinin yerine geçer.

- Plan varken iki kanalda da rastgele hatalar kapalıdır, saniyede 100 sınırı açıktır. Son saat gelince veya plan silinince rastgele akışa dönülür.
- Aynı anda süren yanıt arızaları istek istek sırayla döner.
- **Ulaşılamama:** Süreç ve `/admin` portu açık kalır, `/v1` bağlantıları reddedilir. İki kanal aynı porttadır, bu yüzden arıza kanal almaz ve ikisini birden keser. Webhook gitmez: SMS'in sonucu kaybolur, email'inki yeniden denenir.
- **Bekletme:** Kabul edilmeden bekletilen istek yalnızca "bırak" ile kabul edilir. Bağlantı koparsa veya süre dolarsa kaydedilmez.
- **Yanıtsız kabul** (alıp yanıt vermeme ve 3. anın bekletmesi) webhook da yollamaz; mesajı yalnızca sormak bulur.
- **Çok geç işleme:** İstek yanıtsız kalır, aynı `delivery_id` yeniden gelince eskisi de kabul edilir; gelmezse arıza biterken kabul edilir.
- **Bütün batch'i etkileyenler:** Tanınmayan hata, hiç arızası olmayan tek bir batch'e verilir ve sonucu olağandan 10 kat erken gelir; metnin reddi süresince herkese.
- **Bazı kişileri reddetme:** Bir istekte en fazla 10 kişi reddedilir, sonra biter.
- **Geç webhook** olağan gecikmenin 15 katı sonra gelir (30 saniye).
- Biten veya silinen planın durumu okunabilir kalır.
- `GET /admin/plan` şunları verir: açılış kimliği, her arızanın başladığı ve bittiği an, ilk 429, 503 ve 500, sorulan sorular, bekleyen istek ve `batch_id`'si, yollanacak webhook sayısı, her arızanın etkilediği istekler (`requests`) ve kişiler (`people`).

### Denetim

- **Kişi kişi:** Provider'ın son durumu `deliveries` satırıyla `delivery_id` üzerinden eşleşir; `failed` nedeni hata koduna uyar.
- **Sayılar:** `campaign_stats` = `deliveries` sayımı = `api`'nin döndürdüğü.
- **Çift mesaj:** Aynı adres ve kanalda ikinci kabul, yalnızca önceki "telefona ulaşılamadı" ile bittiyse geçerlidir.
- **İzin:** İzin değiştirici açık kalır. `runner` değişen izinleri saniyede bir okuyup saklar; okuma 2 dakikadan uzun kesilirse söz "denenmedi" olur. Sınır `batch_id` içindeki saattir, 1 saniyelik commit payıyla (D66).
- **Süre:** "Sürdü" anı, provider'ın o kanalda sonradan kabul ettiği ilk mesajdır; başka kampanyanın mesajı da sayılır. Kanalda gönderilecek kimse kalmadıysa "denenmedi" olur.
- **İlk soru:** `runner`, sistemin yazdığı saati kanıt olarak saklar, sonra kendi `provider_sent` satırlarında `next_check_at`'i 20 saniyeye çeker. Kurala uymayan gerçek süre ✗ olur.
- **AI çağrıları:** Tanık sahte AI'dır. Her çağrı yanıtlanmadan önce koşu dosyasına yazılır. Yazmaya başlanan veya askıda kalan çağrı "ücretli" sayılır, 529 sayılmaz. AI koşusunda süreler kampanyanın açılışından başlar.
- **Sonuç** `kept`, `known_limit`, `untested` veya `broken` olur. Hüküm temizlikten önce bir kez verilir ve koşu dosyasına yazılır.
- **Kanıt grupları** (`groups`): Denetlenen her kişi, istek, kanal veya sayı adlı bir gruba girer ("1 mesaj gitti", "2 kez gitti"). `checked`, `broken`, `known` ve `undecided` bu gruplardan toplanır. Sözü bozan grup boşken de 0 ile yazılır. Tanınmayan grup sözü bozar.
- Grup başına toplam sayı saklanır. Kişiler yalnızca sorunlu gruplarda (bozulan söz, bilinen sınır, ayırt edilemeyen, mesajı ulaşmayan) listelenir; ilk 50 kayıt tutulur. Kaydın adımları (istek, kabul, soru, izin değişikliği) saatiyle yazılır. Kişi yalnızca `delivery` kimliğidir.
- **Hız** (`within_speed`): En yoğun saniye, provider'ın istek kayıtlarından kanal başına hesaplanır ve 100 kişiyi aşamaz. Aynı sınırı provider da uygular; geri çevirdiği erken istekler ayrıca sayılır.
- **Kaç kişi kaç mesaj aldı** (`received`): Teslim edilen mesajlar kanal başına 0, 1, 2, 3 ve daha çok diye sayılır.
- Her söz ve her grup, listelenen `delivery` kimlikleriyle birlikte `campaign_id` ve `run_id` taşıyan bir log satırı olur.

### Sahte AI

`runner` içinde, Claude'un akış biçimini konuşur. AI yazarken ölüp yeniden açılan `runner`, düşen üretimi normal API ile tekrar dener. `worker` yalnızca koşunun sabit metninden açılan kampanyayı ona yollar: ayrı `llm.Live` istemcisi, uydurma anahtar, sıfır fiyat. Adresini Compose verir. Diğer kampanyalar etkilenmez.

### `gate`

Yalnızca `runner` ile ortak özel ağdadır, dışarı port açmaz. Üç işi vardır: öldür (servis, sayı veya `worker`'ın container'ı, süre), hepsini aç, durum ver (ayakta mı, sağlıklı mı, son ölüm ve açılış saati). Servis adı ve süre sabit listedendir. Hedef `worker`, River'daki adıyla verilir ve `gate` onu kendi Compose projesinin `worker` container'ları arasında arar; bulamazsa reddeder. `docker compose down` sırasında önce kapanması için `depends_on` ile diğer servislere bağlıdır.

| Yöntem | Yol | İş |
|---|---|---|
| POST | `/kill` | `service`, `seconds` ve `count` veya `worker` (River'daki ad) alır. Kapanan container'ları ve açılacakları saati döner. Listede yoksa 422, yeterli çalışan container yoksa 409, Docker'a ulaşılamıyorsa 503 |
| POST | `/open` | Kapalı olan her şeyi hemen açar |
| GET | `/status` | Docker'a erişim var mı; her container'ın durumu, son açılış ve ölüm saati. Soket yoksa da 200 döner |

- Yanıt, Docker container'ı kapalı gösterince döner. `kill` yanıtı bundan biraz önce gelir ve o arada aynı container ikinci kez seçilebilir.
- Yalnızca `gate` adıyla gelen istek kabul edilir, başka `Host` 403 alır (DNS rebinding).
- Açılacağı saat öldürmeden önce not edilir; Docker'ın yanıtı kaybolsa da container geri açılır.
- Özel ağın dışarı çıkışı yoktur, bu yüzden `gate` telemetri yollamaz, yalnızca konsola yazar. `scc_service_up` metriğini ve olayları `runner` yazar.

### HTTP API

nginx `/api/scenario/` yolunu `runner`'a verir (`events` için buffering kapalıdır). `Host` ve `Origin` kontrolü D64'tedir; hata biçimi §8'dedir.

| Yöntem | Yol | İş |
|---|---|---|
| GET | `/api/scenario/meta` | Arızalar (adı, süreleri, ölüm mü, AI'ın mı, gönderimi durdurur mu), ölüm anları, `worker` sayısı, sözler, AI koşusunun sözleri, hazır senaryolar, Docker'ın kullanılabilirliği, başlamayı engelleyen neden, Grafana portu |
| GET | `/api/scenario/runs` | Son 100 koşu. Seri tek satırdır, koşularını içinde taşır |
| POST | `/api/scenario/runs` | Hazır senaryonun kimliği (`preset`), kendi arızaları (`faults`) veya bütün hazır senaryolar (`preset: "all"`) ile koşu başlatır. Koşunun kimliğini ekran üretir (UUIDv7); aynı kimlik ikinci koşu açmaz |
| GET | `/api/scenario/runs/:id` | Tam durum: arızalar, servisler, sayılar, olaylar, sözler ve kanıt. Seride koşuların listesi ve süren koşunun tam durumu |
| GET | `/api/scenario/runs/:id/events` | SSE: her bağlantıda ve her değişiklikte `state`, 15 saniyede bir `ping` |
| POST | `/api/scenario/runs/:id/stop` | Durdurur |

- Başka koşu (`run_active`) veya kampanya (`campaign_active`) sürüyorsa 409, Docker'a erişim yokken süreç ölümü seçilmişse 409 (`docker_unavailable`), bitmiş koşuyu durdurmak 409 (`run_not_active`), izin verilmeyen arıza, süre veya birleşim 422 döner.
- Bütün koşuları her tarayıcı görür; kampanya bağlantısı yalnızca koşuyu başlatan kimliğe döner.

### Olaylar

| Kaynak | Olaylar |
|---|---|
| `runner` | Koşu başladı, arıza verildi, tekrar denendi, söz denetlendi, koşu bitti |
| `gate` | Servis öldü, container açıldı, servis hazır |
| Provider | Arıza başladı ve bitti, ilk 429, 503 ve 500, provider'a soruldu |
| Postgres (saniyede bir) | İş yarım kaldı, lider değişti, iş kurtarıldı, kanal bekliyor, gönderim yeniden başladı, kanal bitti |

### Ekran

`/scenario` adresindedir. Ayrıntısı ve elenen taslaklar: [Senaryo ekranı](wayfinder/senaryo/issues/10-senaryo-ekrani.md).

### Gözlem

- `runner` her arızayı Grafana'nın `/api/annotations` adresine aralık, "gönderim yeniden başladı"yı nokta olarak yazar; `run_id` ve arıza kimliğiyle etiketler. API tekrarı önlemediği için yazmadan önce koşunun işaretlerini arar. Grafana yanıt vermezse koşu beklemez. Kampanya sayfasında işaretler "Kabul edilen (kişi / 5 sn)" panelinin üstündedir.
- `scc_service_up{service}` ayakta olan container sayısıdır; soket yoksa verilmez. Sistem sayfasında "Servisler" panelindedir.
- Koşunun olayları `campaign_id` ve `run_id` ile loglanır; kampanya sayfasının zaman çizelgesi onları da gösterir. İkisi de metrik etiketi olmaz.
- Veritabanından okunan panellerin açıklamasında "`api` veya Postgres kapalıyken yenilenmez" yazar.
