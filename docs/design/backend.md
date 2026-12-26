# Backend: kod düzeni

Karar: [DECISIONS.md](../../DECISIONS.md) D38. Elenen seçenekler: [ADR 0012](../adr/0012-modular-monolith.md). Davranışın tek kaynağı [spec.md](../spec.md)'dir; bu dosya yalnızca kodun nerede durduğunu anlatır.

## Klasörler

```
cmd/{api,worker,mock-provider}/   her biri ayrı program; yalnızca bağlantıları kurar
internal/
  domain/            tek paket, konuya göre dosyalar: kurallar, durumlar, içerik kontrolü
  application/       use case'ler ve ihtiyaç duydukları interface'ler
    composer/        kampanya oluşturma, talimatla düzeltme, eksik metin, tekrar dene, AI işi
    campaign/        elle düzenleme, kanallar, başlatma, okuma
    delivery/        hazırlama, gönderim, webhook, kontrol, durdurma, bitirme
  infrastructure/    application'daki interface'leri uygular
    postgres/        bütün SQL, migration'lar ve transaction'lar
    river/           iş tipleri, ekleme ve client
    valkey/  llm/  provider/  telemetry/  config/
  presentation/      dışarıdan gelen çağrıyı use case'e çevirir
    httpapi/         HTTP API, SSE, webhook girişi
    worker/          River worker'ları
  mockprovider/      sahte SMS ve email servisi
```

**Bir akış iki use case paketine uyuyorsa:** AI üretimi başlatabilen her istek `composer`'dadır; `acknowledge-unsupported` de oraya girer. Birden çok alana yazan akış, onu başlatan pakette kalır.

## Kim neyi import edebilir

| Paket | İzin verilen |
|---|---|
| `domain` | Standart kütüphane ve UUID |
| `application/*` | `domain`; span ve log için OpenTelemetry ve zap API'si. Birbirini import etmez |
| `infrastructure/*` | `domain`, `application` ve kendi kütüphanesi. Birbirini import etmez; tek istisna `postgres` → `river` |
| `presentation/*` | `domain`, `application` ve kendi kütüphanesi. `worker` → `river` (iş tipleri), `httpapi` → `provider` (webhook gövdesi ve imza) |
| `mockprovider` | `infrastructure/provider` (istek, yanıt, webhook ve imza), `telemetry`, `config` |
| `cmd/*` | Hepsi |

`make test` içindeki bir Go testi import'ları bu tabloyla karşılaştırır ve tabloda olmayanı reddeder. Kuralın tek yeri o testtir, linter'da kopyası tutulmaz.

## Interface'ler

- Onu kullanan `application` paketi tanımlar. Küçüktür ve use case'in ihtiyacına göredir; tablo başına repository yazılmaz.
- Metot adı bir iş adımıdır: `ClaimBatch`, `SaveTurn`.
- "Bu olay bu durumu neye çevirir?" kararını `domain` verir. SQL yalnızca seçer, kilitler ve koşullu yazar.
- LLM'in gerçek ve mock hali aynı interface'i uygular; `AI_API_KEY` varsa `cmd` gerçeğini bağlar (D37). Mesaj provider'ının tek uygulaması HTTP istemcisidir; her iki modda da `mock-provider` programına gider.

## Transaction

pgx ile elle yazılır, ORM yoktur. Use case transaction görmez: değişikliğin tamamını hazırlar ve tek metotla kaydeder. `BEGIN` ve `COMMIT` o metodun içindedir.

```go
result := domain.CloseTurn(batch, response) // pure: decides, does no I/O
err := s.store.SaveTurn(ctx, result)        // one call = one transaction
```

- Durum, sayaç, biten iş ve sonraki iş aynı değerin içindedir; biri unutulup transaction dışında kalamaz.
- Her yazma, okunan eski durumu koşul olarak taşır (D40).
- River işi aynı transaction'a `infrastructure/river` üzerinden eklenir. `JobCompleteTx` her zaman `InsertTx`'ten önce gelir. Bu sıra `postgres` içinde tek yerdedir.
- Aynı kayıttaki kendi sorgularımız pgx `SendBatch` ile birlikte gönderilebilir. River çağrıları, `BEGIN` ve `COMMIT` ayrı round trip'tir.
- `JobCompleteTx`, client'ı River'ın worker context'inden alır. Onu çağıran metotların testi gerçek bir River worker'ı içinde çalışır.

## Üç akış

| Adım | Kampanya oluşturma | 100 kişilik gönderim | Webhook işleme |
|---|---|---|---|
| Giriş | `httpapi` | `worker` | `httpapi` olayları kaydeder, `worker` işler |
| Use case | `composer` | `delivery` | `delivery` |
| Karar (`domain`) | İstek geçerli mi | Yanıtın sınıfı, satırların yeni durumu | Olayın her satırı neye çevirdiği |
| Tek transaction | `campaigns`, `ai_calls`, AI işi | Provider'dan önce: son kontrol ve `sending`. Sonra: durumlar, sayaçlar, biten iş, sonraki iş | Gönderim, sayaç, izin, kapalı adres, kanal, kampanya, `processed_at` |
| Transaction dışı | Yok | Provider çağrısı, Valkey kabul kaydı | Yok |
