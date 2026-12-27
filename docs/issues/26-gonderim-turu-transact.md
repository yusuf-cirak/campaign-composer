# 26: Gönderim turunun adımları use case'e taşınır

Status: done

**Kaynak:** D38, D54, D55; [Yeni yapının bir akışta denenmesi](../wayfinder/mimari/issues/07-ornek-akis.md)

## Ne yapılacak

Son kontrol, tur sonucu ve yarım kalan batch `Transact` ile yazılır. Bekleme ve sıradaki iş kararı `SendChain`'e geçer.

## Önce bitmesi gerekenler

- [25](25-domain-modelleri.md)

## Dikkat

- HTTP API, tablolar ve gönderim davranışı değişmez.
- Kod prototipten birleştirilmez, yeniden yazılır.
- Sıradaki işi bulan sorguda `OFFSET 0` gerekir; onsuz sorgu 1,6 ms yerine 2,9 ms sürer.

## Kabul kriterleri

- [x] Son kontrol, tur sonucu ve yarım kalan batch'in adımları `application/delivery` içindedir (`claim_batch.go`, `save_turn.go`, `recover.go`)
- [x] Kilit sırasını bozan adım, eksik kapanış kontrolü ve yazılmayan sayaç transaction'ı geri aldırır (`TestTransact_RefusesStepsThatBreakItsRules`)
- [x] `Transact` gövdesinde metodun alıcısı kullanılınca test düşer (`TestArchitecture_TransactionsReachNothingOutside`)
- [x] Bekleme süresi, hata serisi ve sıradaki işin anı veritabanı olmadan sınanır (`TestSendChain_NewPauseNeverShortensAnOldOne`, `TestSendChain_Next`)
- [x] Tur sonucunun sorgu sayısı artmaz; sorgu sayısı ve süre bu ticket'a yazılır (Ölçüm bölümü)
- [x] `make test-go` ve `make lint` geçer

## Ölçüm

Aynı ölçüm testi taşımadan önceki ve sonraki kodla çalıştırıldı. Sayılar son kontrolün ve tur sonucunun sorgularıdır, `BEGIN` ve `COMMIT` hariç.

| Durum | Önce | Sonra |
|---|---|---|
| Kabul | 8 + 13 | 8 + 13 |
| Kabul, kampanya biter | 8 + 14 | 8 + 14 |
| Provider'a ulaşılamadı | 8 + 13 | 8 + 13 |
| Hatadan sonra kabul | 8 + 11 | 8 + 11 |
| 429 | 8 + 13 | 8 + 13 |
| İstek reddedildi | 8 + 13 | 8 + 13 |
| Yanıt yok | 8 + 11 | 8 + 11 |

100 kişilik tur sonucunun süresi, dönüşümlü üç koşu, her birinde 147 tur:

| | Önce | Sonra |
|---|---|---|
| p50 | 4,73-5,74 ms | 4,81-5,27 ms |
| p90 | 5,53-6,94 ms | 5,59-6,28 ms |

Kapanmış kanala geç gelen yanıtta sayaçlar artık okunmaz (1 sorgu eksik).
