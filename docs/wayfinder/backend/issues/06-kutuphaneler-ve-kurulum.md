# Kütüphaneler, config ve bağımlılık kurulumu

Type: grilling
Status: resolved
Blocked by: 01, 02

## Question

Seçilen kütüphaneler nasıl kullanılır, kalan seçimler nelerdir?

- koanf: kaynaklar, tek config tipi, açılışta doğrulama, anahtarların loga düşmemesi.
- Elle bağımlılık kurulumu: `api` ve `worker` ortak parçaları tekrar etmeden nasıl kurulur ve ters sırada nasıl kapanır?
- Eşzamanlılık: `errgroup` olmadan süreç, SSE okuyucusu ve arka plan yazmalarının yaşam döngüsü.
- `encoding/json/v2` her yerde kullanılır: Fiber'a bağlanması, AI çıktısı ve webhook için bilinmeyen alanı reddeden ayar.
- Kalanlar: UUIDv7, provider'ın HTTP istemcisi, test yardımcıları, linter.

"River, Fiber ve loglama araçlarının doğrulanması" araştırmasından gelenler:

- **Valkey açılışta kapalıysa** client oluşmaz (rueidis ile ölçüldü; valkey-go onun fork'udur, aynı kurulum kodu okundu, ayrıca denenmedi). Bu D41'e aykırıdır. Öneri: `ForceSingleClient` ve `valkeyotel.WithClient`. İkincisi kaynakta `Deprecated` işaretlidir. Diğer yol, bağlanana kadar arka planda yeniden kurmaktır.
- valkey-go'nun kendi retry'ı varsayılan açıktır; tek katmanda retry kuralı için kapatılır.
- River'ın kapanma beklemesi varsayılan olarak sınırsızdır, sınır verilmelidir.

## Answer

Karar: D57 (yeni). Elenen seçenekler ve ölçümler: [ADR 0030](../../../adr/0030-kutuphaneler-ve-kurulum.md). Kod karşılığı: [design/backend.md](../../../design/backend.md), Kurulum ve yaşam döngüsü, Kütüphane ayarları. Kapanma süreleri ve ayar adları: [spec §2](../../../spec.md).

- **Config:** Varsayılanlar ve ortam değişkenleri, `SCC_` öneki, açılışta doğrulama. AI anahtarını yalnızca `worker` görür.
- **Kurulum:** Ortak açılış `infrastructure/bootstrap` paketinde; adı ve katmanı kullanıcı seçti.
- **Yaşam döngüsü:** River 130, `api` 10, `worker` için Compose 150 saniye bekler.
- **JSON:** Sorudaki isteğin tersine, webhook'ta bilinmeyen alan reddedilmez; yoksa provider'ın eklediği tek alan bütün sonuçları düşürür.
- **UUID:** Standart `uuid` paketi ve `ID[T]`. Düz `type X uuid.UUID` JSON'a base64 yazar.
- **Valkey:** `ForceSingleClient`, `DisableRetry` ve `WithClient`; kapalı açılış valkey-go ile ölçüldü.
- **Provider istemcisi:** `net/http`, iki gizli POST tekrarı kapalı.
- **Test ve linter:** `go-cmp`, `testcontainers-go`, `testify` yok; `make lint` ayrı.
