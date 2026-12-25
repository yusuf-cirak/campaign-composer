# Davranış verisi key-value satırlarında tutulur

Müşteri davranışlarının özellikleri önceden bilinmez ve AI beklenmedik özellikleri sorgulayan kurallar üretir. Bu yüzden her özellik ayrı satırdır ve izinli özellikler tek bir Go katalogundadır.

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D1, D2.

## Elenen seçenekler

- `category` ve `amount` gibi sabit kolonlar: yeni veri tiplerini taşıyamaz.
- Olay başına JSONB: diskte daha küçüktür ve aynı olayın birden çok özelliğini daha hızlı filtreler. Ancak tek özellik filtresinde yavaş kaldı ve en hızlı hali her alana ayrı index gerektirir.
- "Son 30 günde 3 kez" gibi hazır özet değerler: her gün eskir ve farklı bir zaman aralığını yanıtlayamaz.
- Ayrı bir `event_definitions` tablosu. Aynı bilgi için ikinci bir yer oluştururdu.

## Ölçüm

Postgres 17, sentetik veri, tek bağlantı, veri cache'te.

| 3 milyon olay | JSONB, genel index | JSONB, alana özel index | Key-value |
|---|---|---|---|
| Tek özellik filtresi | 28 ms | 5 ms | 1,4 ms |
| Aynı olayda iki özellik | 29 ms | 4 ms | 18 ms |

| 1 milyon olay, olay başına 3 özellik | JSONB | Key-value |
|---|---|---|
| Tablo | 126 MB | 209 MB |
| Index'ler | 89 MB | 270 MB |
| Toplam | 215 MB | 479 MB |

Olay başına tek özellik olduğunda key-value tablosu daha küçüktür (74 MB'a karşı 84 MB). Bu projenin veri boyutunda disk farkı önemsizdir.
