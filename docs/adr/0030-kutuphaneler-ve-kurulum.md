# Go'nun kendi araçları öncelikli, kurulum elle

Backend kütüphaneleri az tutulur: Go'nun standart kütüphanesi yettiği yerde paket eklenmez. Bağımlılıklar elle bağlanır, `api` ve `worker` ortak açılış kodunu paylaşır.

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D57.

## Elenen seçenekler

- **`wire` ve `errgroup`:** Kullanıcı istemedi. İki programlı bir projede kurulum elle okunur kalır; `WaitGroup.Go` ve `WithCancelCause` ilk hatada durdurmaya yeter.
- **YAML config dosyası:** `.env` yanında ikinci bir kaynak olurdu ve hangisinin geçerli olduğu karışırdı.
- **Bütün sayıları ayar yapmak:** Kurtarma süresi 10 saniye yapılırsa hâlâ çalışan 30 saniyelik iş çökmüş sayılabilir. Birbirine bağlı süreler kodda durur.
- **AI anahtarını `api`'ye de vermek:** `api` AI çağırmaz, yalnızca modu gösterir. İnternete açık süreçte gereksiz anahtar riski olurdu.
- **Webhook'ta bilinmeyen alanı reddetmek:** Provider gövdeye yeni bir alan ekleyince bütün webhook'lar düşer ve sonuçlar gecikir. İmza kaynağı zaten doğrular.
- **sonic:** Tekrar eden alanı hiçbir ayarla reddetmez; `encoding/json/v2` reddeder.
- **`google/uuid`:** Go 1.27'nin standart `uuid` paketi UUIDv7 üretir.
- **`type CampaignID uuid.UUID`:** Metotlarını kaybeder, JSON'a base64 yazılır. **Struct'a gömmek** de olmaz: pgx okuyamaz.
- **Valkey client'ını arka planda yeniden kurmak:** Kütüphanenin yaptığı işi eşzamanlılık koduyla tekrarlardı.
- **Fiber'ın HTTP istemcisi:** Denenmedi. `net/http`'nin hangi isteği kendiliğinden tekrarladığı [dokümanında](https://pkg.go.dev/net/http#Transport) yazılıdır; çift mesaj riski için bu önemlidir.
- **`testify`:** Standart `testing` ve `go-cmp` yeter; interface'ler küçük olduğu için mock'lar elle yazılır.
- **Ortak açılış paketi için başka adlar:** `cmd/internal/app` yerine `infrastructure` katmanı, `servicedefaults` yerine `bootstrap` seçildi.

## Ölçüm

27 Aralık 2026. Go 1.27.4, pgx v5, Postgres 18, valkey-go v1.0.81, Valkey 9.2.2, koanf v2.4.1, Fiber v3. Atılacak kodla, tek çalıştırma.

| Deneme | Sonuç |
|---|---|
| `ID[T]` ile pgx (tekil, dizi) ve JSON | Çalıştı |
| `uuid.UUID` gömülü struct ile pgx | Okuma hatası |
| Valkey kapalıyken `valkey.NewClient` ve `valkeyotel.NewClient` | Client dönmedi |
| `ForceSingleClient` ve `valkeyotel.WithClient` | Client döndü; Valkey açılınca ve yeniden başlayınca kendisi bağlandı |
| koanf: `LIMIT=abc` / `LIMIT=` / `LIMTI=5` | Hata / sessizce 0 / fark edilmedi |
| `Secret` tipi: `fmt`, `slog`, JSON | `[redacted]` |
| Fiber ve sıkı `json/v2`: bilinmeyen, tekrar eden, farklı harfli alan | Üçü de 400 |

**Denenmedi:** zap'te `Secret`, linter'ın Go 1.27 ile çalışması, 130 ve 150 saniyelik kapanma. İlk ikisi ve Valkey'in kapalı açılışı ticket 02'nin kabul kriteridir.

## Bilinen sınır

`valkeyotel.WithClient` kaynakta `Deprecated` işaretlidir. Sürüm sabitlenir; kaldırılırsa test haber verir.
