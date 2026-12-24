# Smart Campaign Composer: Spec

Status: ready-for-agent

Kararların nedenleri [DECISIONS.md](../DECISIONS.md) dosyasındadır. Bu dosya ne yapılacağını anlatır. `D` numaraları oradaki kararlara işaret eder.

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
| `api` | HTTP API, AI çağrıları, SSE. Tek kopya çalışır |
| `worker` | Outbox iletimi, alıcı hazırlama, gönderim, belirsiz sonuç sorgusu, izin değiştirici, temizlik. Birden çok kopya çalışabilir |
| `mock-provider` | Sahte SMS ve email servisi |
| `postgres`, `nats` | Veri ve JetStream |
| `otel-lgtm` | İz, metrik, log ve hazır dashboard |

**Teknolojiler:** Go 1.27.4+, Fiber v3, pgx, goose, Bifrost; React, TypeScript, Vite, TanStack Router ve Query, shadcn.

`api` ve `worker` aynı Go modülündedir. İkisi de açılırken Postgres kilidi altında migration'ı ve tablo boşsa seed'i çalıştırır.

`.env` içinde `AI_API_KEY` varsa canlı mod, yoksa test modu (mock LLM) çalışır. `GET /api/meta` modu ve modeli döner, key'i asla dönmez; arayüz bunu rozet olarak gösterir. `.env` git'e girmez, `.env.example` girer.

**Düzgün kapanma:** Servis kapanma sinyali alınca hazır olmadığını bildirir. `worker` yeni satır almaz, süren provider çağrılarının sonucunu yazar ve göndermediği satırları bırakır. `api` süren AI üretimlerini bitirir; 30 saniyede bitmeyenler `failed` olur. Compose bekleme süresi buna göre ayarlanır.

### Modüller

Klasör yapısı ve kurallar [CLAUDE.md](../CLAUDE.md) dosyasındadır.

| Modül | Tablolar | `contracts` ile sunduğu |
|---|---|---|
| `audience` | `customers`, `customer_behaviors` | Katalog, kural doğrulama, sayma, ID listesi, son kontrol, izin kapatma |
| `composer` | `ai_calls`, `ai_budget` | Kural üretme, içerik üretme, içerik doğrulama |
| `campaign` | `campaigns`, `outbox` | - (`campaign.launched` olayını yayınlar) |
| `delivery` | `jobs`, `campaign_channels`, `campaign_stats`, `deliveries`, `channel_state`, `outbox` | Sayaç okuma; `delivery.expanded`, `delivery.completed`, `delivery.failed` olayları |

Bağımlılık yönü: `composer` → `audience`; `campaign` → `audience`, `composer`, `delivery`; `delivery` → `audience`. `delivery`, `campaign` modülünü import etmez; başlatma olayının tipi `delivery/contracts` içindedir.

`campaign` durumu, `delivery` olaylarıyla koşullu olarak ilerler; tekrar gelen olay durumu geri almaz.

## 3. Veri modeli

| Tablo | Kolonlar ve kurallar |
|---|---|
| `customers` | `id`, `first_name`, `last_name`, `email`, `phone`, `city`, `birth_date`, `gender`, `registered_at`, `sms_consent`, `email_consent` |
| `customer_behaviors` | `event_id`, `customer_id`, `behavior_type`, `behavior_key`, `value_text`, `value_numeric`, `occurred_at`. PK: `event_id + behavior_key`. Değer kolonlarından tam olarak biri doludur |
| `campaigns` | `id`, `owner_id`, `prompt`, `status`, `version`, `brief`, `rule`, `unsupported`, `unsupported_ack_at`, `sms_text`, `email_subject`, `email_body`, `launched_at`, `finished_at` |
| `jobs` | `campaign_id` (PK), kural, metin ve kanalların başlatma anındaki kopyası, `launched_at`, `expanded_at`, `finished_at` |
| `campaign_channels` | `campaign_id`, `channel`, `target_count`, `last_claimed_at` |
| `campaign_stats` | `campaign_id`, `channel`, `status`, `reason`, `count`. PK: ilk dört kolon |
| `deliveries` | `id` (provider'a giden `message_id`), `campaign_id`, `customer_id`, `channel`, `status`, `reason`, `attempts`, `ambiguous_attempts`, `next_attempt_at`, `lease_token`, `lease_expires_at`. Unique: `campaign_id + customer_id + channel` |
| `channel_state` | `channel`, `next_send_at`, `paused_until`, `pause_reason`, `consecutive_failures` |
| `outbox` | `id`, `topic`, `payload`, `trace_context`, `created_at`, `published_at` |
| `ai_calls` | `id`, `campaign_id`, `kind`, `request_key` (unique), `model`, `status`, token sayıları, `cost_usd` |
| `ai_budget` | `day`, `reserved_usd`, `spent_usd` |

- Her davranış olayı, özelliklerine ek olarak `behavior_key = 'event'`, `value_numeric = 1` satırı yazar. Özelliksiz koşullar bu satırı sayar.
- `customer_behaviors` index'leri: `(behavior_type, behavior_key, value_text, occurred_at, customer_id)` ve aynı sırayla `value_numeric`. İkisi de yalnızca dolu değerleri kapsar.
- Claim için `deliveries` üzerinde yalnızca `pending` satırları kapsayan index vardır.

### Kampanya durumları

`generating` → `ready` → `queued` → `sending` → `completed`

- `generating` → `rejected`: istek kampanya değildir.
- `generating` → `failed`: AI çağrısı başarısızdır. Pazarlamacı yeniden dener.
- `queued` → `failed`: alıcı hazırlama 5 denemede başarılamadı. Hiç mesaj gitmemiştir, neden ekranda gösterilir.
- `ready` durumunda düzenleme yapılabilir; `queued` ve sonrası değiştirilemez.
- `api` açılırken yarım kalmış `generating` kampanyaları `failed` yapar. Kendiliğinden yeni AI çağrısı yapmaz.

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
- Kampanyada aynı anda tek üretim çalışır, ikincisi 409 alır.
- Desteklenmeyen koşul varsa içerik çağrısı pazarlamacının onayından sonra yapılır.
- Kitle 0 olduğu için içerik üretilmediyse, kitle düzeltilip sayı 0'dan büyük olunca içerik üretilir.
- Kitle 0 iken veya günlük tavan dolunca ekranda nedeni yazılır.

### Maliyet ve retry

- Çağrıdan önce en yüksek olası maliyet `ai_budget` içinde tek bir koşullu `UPDATE` ile ayrılır. Yer yoksa çağrı yapılmaz. Sonuçta gerçek maliyet yazılır.
- Fiyatı bilinmeyen model ile uygulama açılmaz; bedava sayılmaz.
- Bifrost retry'ı kapalıdır. 429 ve 5xx için 1 kez tekrar edilir, `Retry-After` uygulanır. Timeout ve ekrana metin akmaya başladıktan sonraki hatalar tekrar edilmez.
- Her istek `request_key` taşır; aynı anahtar ikinci çağrı başlatmaz.
- İstek limiti: kimlik başına dakikada 10, IP başına dakikada 30. IP yalnızca kendi nginx'imizin başlığından okunur.

### Akış

Üretim, HTTP isteğinden bağımsız çalışır. Backend gelen JSON'dan metin alanlarını ayıklayıp SSE ile yollar. Yeniden bağlanan ekran o ana kadarki metni alır.

## 6. Gönderim

### Başlatma

Tek transaction: `UPDATE campaigns SET status = 'queued' ... WHERE id, owner_id, status = 'ready' ve version uyuyorsa`, ardından outbox kaydı. Hiç satır değişmezse 409 döner. Başlatma öncesinde içerik geçerli, desteklenmeyen koşullar onaylı ve sayı 0'dan büyük olmalıdır.

### Hazırlama

1. Worker outbox kaydını JetStream'e yollar, onay gelince `published_at` yazar.
2. Tüketici, olaydaki kural, metin ve kanalları `delivery.jobs` tablosuna kopyalar.
3. Her kanal için `audience` modülünden kurala uyan ve izni olan kişilerin ID'lerini 5.000'erlik sayfalarla alır, `ON CONFLICT DO NOTHING` ile `deliveries` tablosuna yazar.
4. Son sayfadan sonra tek transaction'da `target_count`, `pending` sayacı, `expanded_at` ve "hazır" olayı yazılır. Sonra JetStream'e onay verilir. Gönderim ancak bundan sonra başlar.
5. `expanded_at` doluysa iş tekrar yapılmaz. Yarıda kalırsa baştan çalışması zararsızdır.

### Gönderim döngüsü

Her worker her kanal için birden çok gönderici çalıştırır.

1. **Claim:** `last_claimed_at` değeri en eski kampanyadan en fazla 100 satır, `FOR UPDATE SKIP LOCKED` ile alınır; yeni `lease_token` ve 60 saniyelik süre yazılır.
2. **Sıra:** `channel_state.next_send_at` tek `UPDATE` ile 1,05 saniye ileri alınır. Kalan bekleme DB saatine göre döner, worker yerel monotonik saatle bekler; böylece makineler arası saat farkı önemsizdir.
3. **Son kontrol:** Sıradan yaklaşık 200 ms önce yapılır. `audience` modülü 100 ID için izni ve kuralı tek sorguda kontrol eder, uygun olanların adres ve adını döner; `delivery` sonucu tek transaction'da yazar. Kanal duraklatıldıysa satırlar bırakılır. İzni kalkan veya kurala uymayan `skipped`, kalan `sending` olur.
4. **Çağrı:** Worker sırasına 50 ms'den fazla geç kaldıysa göndermez, satırları `pending` yapar ve yeni sıra alır. Zaman aşımı 10 saniyedir ve lease bitişini aşamaz.
5. **Yazma:** Sonuç yalnızca `lease_token` hâlâ eşleşiyorsa yazılır; sayaçlar aynı transaction'da değişen satır kadar güncellenir. DB hatasında 5 kez artan beklemeyle denenir. Yazılamazsa satır `sending` kalır.

### Hata sınıfları

D21'deki tabloya ek olarak:
- 500 ve 502 yanıtları belirsiz sayılır, çünkü istek provider'a ulaşmıştır.
- Bekleme: `min(2^deneme saniye, 60)` ve tam jitter. 5 denemeden sonra `failed`.
- `Retry-After` yoksa veya okunamıyorsa kanal 5 saniye durur. Yeni süre öncekini kısaltamaz.
- Art arda 5 kanal hatasında kanal 30 saniye durur, sonra tek batch ile denenir.
- 401 ve 403'te kanal `auth` nedeniyle durur, dakikada bir denenir ve ekranda gösterilir.

### Belirsiz sonuç

1. Timeout alan veya lease süresi `sending` iken dolan satır `unknown` olur.
2. En az 10 saniye sonra provider'a `message_id` ile sorulur, bulunamazsa 10 saniye sonra bir kez daha.
3. Bulunursa provider'ın sonucu yazılır. Sorgunun kendisi hata alırsa "bulunamadı" sayılmaz, beklenip yeniden sorulur.
4. Bulunamazsa satır `pending` olur ve izin kontrolü dahil normal döngüye girer. İki tekrardan sonra hâlâ belirsizse `failed`, neden `unknown_outcome`.

`pending` iken lease süresi dolan satır hiç gönderilmemiştir ve doğrudan yeniden alınabilir.

### Bitiş ve temizlik

`expanded_at` dolu ve kesinleşmemiş satır yoksa kampanya `completed` olur. `deliveries` satırları bitişten 7 gün sonra silinir, sayaçlar kalır.

## 7. Canlı takip

- Worker sonuç yazdıktan sonra NATS'a "kampanya X değişti" bildirimi yollar. Bildirim sayı taşımaz.
- `api` bildirimi alınca sayıları DB'den okur ve en fazla saniyede 4 kez SSE ile yollar.
- NATS kapalıysa `api` 2 saniyede bir DB'ye bakar.
- Ekran: hedef, gönderilen, bekleyen, atlanan ve başarısız sayıları; nedenler; kanalın duraklama nedeni ve bitiş anı.

## 8. HTTP API

| Yöntem | Yol | İş |
|---|---|---|
| POST | `/api/campaigns` | İstekten kampanya oluşturur. `Idempotency-Key` ister |
| GET | `/api/meta` | Çalışma modu ve model |
| GET | `/api/campaigns`, `/api/campaigns/:id` | Yalnızca kendi kampanyaları |
| GET | `/api/campaigns/:id/events` | SSE |
| POST | `/api/campaigns/:id/audience/revise` | Kitleyi talimatla değiştirir |
| POST | `/api/campaigns/:id/content/:channel/revise` | Metni talimatla değiştirir |
| PATCH | `/api/campaigns/:id/content/:channel` | Elle düzenler |
| PATCH | `/api/campaigns/:id/channels` | Kanalları değiştirir |
| POST | `/api/campaigns/:id/acknowledge-unsupported` | Desteklenmeyen koşulları onaylar |
| POST | `/api/campaigns/:id/launch` | Başlatır |

- Değiştiren her istek `version` taşır, eskiyse 409 döner.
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
- İzin değiştirici varsayılan olarak 5 saniyede 10 rastgele müşterinin iznini tersine çevirir ve 2 dakika sonra eski haline döndürür. Aynı anda en fazla yaklaşık 240 müşteri değişiktir. Geri dönüş bilgisi DB'de tutulur. Ayarla kapanır. Birden çok worker'da yalnızca biri çalıştırır.

## 11. Gözlemlenebilirlik

- İz: istek → AI çağrısı; başlatma → outbox → hazırlama → batch → provider. Outbox kaydı iz bilgisini taşır.
- Metrikler: kanal ve nedene göre gönderim, retry, 429, belirsiz sonuç, lease kaybı, bekleyen satır, outbox yaşı, provider süresi, AI çağrısı, token ve maliyet.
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
