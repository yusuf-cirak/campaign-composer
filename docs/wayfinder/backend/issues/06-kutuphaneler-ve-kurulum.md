# Kütüphaneler, config ve bağımlılık kurulumu

Type: grilling
Status: open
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
