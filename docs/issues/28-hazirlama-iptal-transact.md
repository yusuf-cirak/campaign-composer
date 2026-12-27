# 28: Hazırlama, iptal ve kapanış use case'e taşınır

Status: done

**Kaynak:** D38, D54, D55; [Taşıma sırası](../wayfinder/mimari/issues/11-tasima-sirasi.md)

## Ne yapılacak

Son akışlar da `Transact` kullanır. Kampanyanın bitişine `Campaign` karar verir ve eski yardımcılar silinir.

## Önce bitmesi gerekenler

- [27](27-webhook-transact.md)

## Dikkat

- HTTP API, tablolar ve gönderim davranışı değişmez.
- Hazırlama ve iptalde satırlar Go'ya yüklenmez, toplu SQL kalır.

## Kabul kriterleri

- [x] Hazırlama, kanal iptali ve bekleyenleri bitirmenin adımları `application/delivery` içindedir (`prepare.go`, `cancel.go`, `settle.go`)
- [x] Açık kanalın tanımı SQL'de tekrar edilmez (`CampaignChannel.IsDone`, `Campaign.CompleteIfDone`; `TestCampaignChannel_CountersFollowThePeople`)
- [x] `postgres` içinde eski akış yardımcıları kalmaz; SQL dosyaları tabloya göre adlandırılır
- [x] 5.000 kişilik hazırlamanın sorgu sayısı artmaz; sorgu sayısı ve süre bu ticket'a yazılır (Ölçüm bölümü)
- [x] `make test-e2e` geçer
- [x] `make test-go` ve `make lint` geçer

## Ölçüm

Aynı ölçüm testi 27'nin koduyla ve bu ticket'ın koduyla çalıştırıldı. Sayılar bir transaction'daki sorgulardır, `BEGIN` ve `COMMIT` hariç. Birden çok sayı, art arda gelen transaction'ları gösterir. "5.000 kişi" kanal başınadır, yani 10.000 gönderim yazılır.

| Durum | Önce | Sonra |
|---|---|---|
| 5.000 kişiyi hazırlama | 13 | 13 |
| Aynı işin ikinci kopyası | 1 | 1 |
| Kimseye ulaşmayan kampanyayı hazırlama | 6 | 6 |
| Kanal iptali | 5 | 5 |
| İptali yineleme | 1 | 1 |
| Bekleyen 5.000 kişiyi atlama | 9 + 3 | 9 + 2 |
| Bekleyen 100 kişiyi atlama | 9 | 9 |
| Süresi dolan iki kanal | 9 + 10 | 9 + 10 |

Süre, dönüşümlü üç koşu, her birinde 25 tekrar:

| | Önce | Sonra |
|---|---|---|
| Hazırlama, p50 | 391-398 ms | 395-397 ms |
| Hazırlama, p90 | 409-415 ms | 407-428 ms |
| 5.000 kişiyi atlama, p50 | 62-63 ms | 62-65 ms |
| 5.000 kişiyi atlama, p90 | 65-66 ms | 65-70 ms |

## Sonradan düzeltilen

Bu ticket kapanırken iptalde kalanlar ve süresi dolanlar hâlâ 5.000'erlik gruplarla Go'ya yükleniyordu. Bu D54'e uymuyordu, kullanıcı SQL'de kalmasına karar verdi. `EndWaiting` artık tek `UPDATE` çalıştırır (`TestCancel_HugeChannelSurvivesACrashAndBlocksNobody`, `TestErrors_PeopleExpireADayAfterTheLaunch`). Aynı işte kalıcı adres hataları da kişi başına bir sorgu yerine kampanya kanalı başına tek sorguyla yazılmaya başladı (`NoteAddressFaults`).

Dönüşümlü üç koşu, p50:

| | Önce | Sonra |
|---|---|---|
| Bekleyen 5.000 kişiyi atlama | 71-103 ms | 56-70 ms |
| 900 sabit hat hatasını işleme | 287-303 ms | 57-59 ms |
| 100 sabit hat hatasının sorgu sayısı | 109 | 10 |

Kullanıcı ardından "döngüde sorgu olmaz" kuralını koydu (D54). Kampanya başına atılan sorgular tek tura indi. Tur sayısı, 1 ve 5 kampanya için:

| | Önce | Sonra |
|---|---|---|
| Webhook sonuçları | 17 ve 61 | ikisinde de aynı |
| Yarım kalan hazırlamalar | 5 ve 21 | ikisinde de aynı |
| Sahipsiz AI işleri | 7 ve 31 | ikisinde de aynı |

Tek kampanyalı 900 olayda süre değişmedi (p50 20-22 ms). Webhook olaylarını tek sorguyla almak denendi ve geri alındı: sıradan webhook'u 1-2 ms yavaşlattı, zaten döngü değildi.
