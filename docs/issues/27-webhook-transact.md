# 27: Webhook ve kontrol sonuçları use case'e taşınır

Status: done

**Kaynak:** D38, D42, D54, D59; [SQL'de kalan kurallar](../wayfinder/mimari/issues/03-sqldeki-kurallar.md)

## Ne yapılacak

Webhook olaylarını ve provider'a sorulan sonuçları işleyen akışlar `Transact` kullanır. Provider'ın hata kodları provider adaptöründe çevrilir.

## Önce bitmesi gerekenler

- [26](26-gonderim-turu-transact.md)

## Dikkat

- HTTP API, tablolar ve gönderim davranışı değişmez.
- Tablolar ham provider kodunu saklamayı sürdürür.
- Adresin kapanması SQL'de kalır.

## Kabul kriterleri

- [x] Webhook ve kontrol yanıtının adımları `application/delivery` içindedir (`apply_results.go`, `results.go`)
- [x] `domain` içinde provider kodu kalmaz (`provider/codes.go`; `TestCodes_Explain`)
- [x] Bir batch'in tümünün aynı nedenle başarısız olduğuna `domain` karar verir ve bu veritabanı olmadan sınanır (`TestJudgeBatch_OnlyBeforeTheFirstDelivery`)
- [x] Sorgu sayısı artmaz; sorgu sayısı ve süre bu ticket'a yazılır (Ölçüm bölümü)
- [x] `make test-go` ve `make lint` geçer

## Ölçüm

Aynı ölçüm testi 26'nın koduyla ve bu ticket'ın koduyla çalıştırıldı. Sayılar bir transaction'daki sorgulardır, `BEGIN` ve `COMMIT` hariç.

| Durum | Önce | Sonra |
|---|---|---|
| 100 teslim | 9 | 9 |
| 100 teslim, kampanya biter | 13 | 13 |
| Üç kampanya, her birinde 100 teslim | 21 | 19 |
| Üç kampanya birden biter | 33 | 31 |
| 100 kişi yeniden denenecek | 12 | 12 |
| Batch'in tümü metin nedeniyle reddedildi | 13 | 12 |
| Batch'in tümü bilinmeyen kod aldı, kanal duraklar | 13 | 12 |
| Üç kampanyada bilinmeyen kod, kanal duraklar | 27 | 20 |
| 100 STOP | 9 | 9 |
| 100 sabit hat | 110 | 109 |
| Provider'a soruldu, yeni sonuç yok | 4 | 4 |
| Provider'a soruldu, yanıt vermedi | 4 | 4 |

900 olaylık bir transaction'ın süresi, dönüşümlü üç koşu, her birinde 60 transaction:

| | Önce | Sonra |
|---|---|---|
| p50 | 18,18-18,87 ms | 18,26-18,59 ms |
| p90 | 19,72-20,98 ms | 19,88-20,49 ms |
