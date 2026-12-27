# Gönderim sırasında önce kampanya kanalı kilitlenir

Aynı kampanyanın gönderimlerine tur, webhook, kontrol ve iptal işleri aynı anda yazabilir. Hepsi önce `campaign_channels` satırını kilitler, sonra okur ve karar verir.

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D55, D18 ve D19.

## Elenen seçenekler

- **Önce `deliveries`, sonra `campaign_stats` (önceki tasarım):** Kilit beklemesi biraz daha azdır, ama kanalın durumu karar verilirken kilitli değildir. Provider 503 döndüğü sırada kanal kapatılırsa tur, kapatma işi geçtikten sonra 100 kişiyi yeniden `pending` yapar ve kanal hiç kapanmaz.
- **Kilitsiz okuyup eski durumu koşul yapmak:** Çakışan webhook olayı işlenmeden kalır, yeniden deneme kodu ister. Hazırlık ekranındaki düzenlemelerde çakışma nadir olduğu için orada `version` ile bu yol kullanılır.
- **Takılan kampanyayı arayan periyodik onarım:** Kilit hatasını gizler. Kural testte tek sorguyla denetlenir.
- **Kişileri 5.000'erlik sayfalarla yazmak (önceki tasarım):** Toplam süreyi kısaltmaz, yarım kalmış kitle durumu doğurur.
- **Zincirde önce bekleyene bakıp sonra işi bitirmek:** Aradaki anda eklenen kişi, periyodik iş bulana kadar işsiz kalır.
- **Kurtarma süresini kısaltmak:** River çöken işleri 30 saniyede bir aradığı için kazancı küçüktür; yavaş ama sağlam işin iki kopya çalışma ihtimalini artırır.

## Ölçüm

26 Aralık 2026, Postgres 17, River v0.51.3, Go 1.27.4 (Windows), Docker. Sadeleştirilmiş tablolar; segment kuralı sorgusu dahil değildir. Kod: `research/lock-order` branch'i.

| Son iki satır aynı anda biter | Takılan kampanya |
|---|---|
| Kilitsiz, aynı kanal | 499 / 500 |
| Kilitsiz, iki ayrı kanal | 499 / 500 |
| Kilitli, iki durumda da | 0 / 500 |

| 100 kişinin `sending` yazılması (200 tur) | p50 | p99 |
|---|---|---|
| Webhook yok | 5,7 ms | 7,3 ms |
| Önce kanal, saniyede 100 olay | 6,0 ms | 8,9 ms |
| Önce kanal, aralıksız 1.000'lik olay grupları | 6,0 ms | 15,6 ms |
| Önce `deliveries`, aralıksız 1.000'lik olay grupları | 5,1 ms | 8,5 ms |

| Tek transaction'da hazırlama, iki kanal | Süre |
|---|---|
| 10.000 müşteri | 256 ms |
| 1 milyon müşteri | 25,9 sn |

Uygulamanın kendi koduyla, 10.000 müşteride İstanbul örneğinin kuralı 1.000 gönderimi 66 ms'de yazdı (`TestPrepare_TenThousandCustomers`, test container'ı, 27 Aralık 2026).

| Zincir biterken kişi eklenir | İşsiz kalan |
|---|---|
| Önce bak, sonra bitir | 4 / 120 |
| Önce bitir, sonra bak | 0 / 120 |

İki yarış sırası ayrıca tek tek zorlandı, ikisinde de kişi işsiz kalmadı. River atladığı eklemede de var olan iş satırını kilitler ([sorgu](https://github.com/riverqueue/river/blob/v0.51.3/riverdriver/riverpgxv5/internal/dbsqlc/river_job.sql)); sıranın dayanağı budur ve River sürümü değişince test yeniden çalışmalıdır.

## Bilinmeyen

Yok. Son kontroldeki segment kuralı sorgusu sonradan ölçüldü: 100 kişi için en büyük kuralda 4,8 ms ([ADR 0001](0001-davranis-verisi-jsonb.md)).
