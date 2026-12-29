# 42: Uçtan uca koşular ve README

Status: done

**Kaynak:** D62, D64; spec §12, §14; [ADR 0036](../adr/0036-senaryo-modu.md)

## Ne yapılacak

`make test-e2e` üç koşuyu ekranla aynı yoldan çalıştırır. `README.md` modu ve güvenlik uyarısını anlatır.

## Önce bitmesi gerekenler

- [38](38-ai-arizalari.md)
- [39](39-kosunun-gozlemi.md)
- [41](41-hepsini-calistir.md)

## Dikkat

- Go testinin varsayılan sınırı 10 dakikadır, 15'e çıkarılır.
- `TestCrash_ChannelsGoOnWithinTwoMinutes` ve Docker kodu silinir; `make test` içindeki çökme testleri kalır.
- `TestWeb_InventedAddressDoesNotPassTheLimit` istek hakkını bitirdiği için en son koşar.

## Kabul kriterleri

- [x] Kesintide ölen worker, 30 saniyelik `api` ölümü ve bozuk AI yanıtı ✓ verir; ✗ ve "denenmedi" testi düşürür ve nedenini yazar
- [x] İlk koşuda `runner` öldürülür, koşu yine ✓ ile biter
- [x] Yabancı `Origin` ve `Host` nginx üzerinden de reddedilir
- [x] Test bitince container, ağ ve volume kalmaz
- [x] Süre ölçülür ve README'ye yazılır; hedef en çok 12 dakika
- [x] README senaryo modunu, `gate`'in Docker yetkisini ve riskini, `SCC_DOCKER_SOCKET` ile kapatmayı ve soket bağlanamazsa gereken komutu yazar
- [x] README'deki servis çizimi ve bilinen sınırlar günceldir
- [x] `make test`, `make test-e2e` ve `make lint` geçer

## Sonuç

29 Aralık 2026, 24 çekirdek, üç komut aynı anda, art arda iki temiz koşu:

| Komut | Süre |
|---|---|
| `make lint` | 78 sn |
| `make test-e2e` | 234 sn |
| `make test` | 291 sn |
| `make check` (hepsi birlikte) | 290 sn |

- `make test-e2e` dört Compose projesine bölündü (D62). Üç senaryo koşusu ayrı testlerdir: `TestOutage_DeadWorkersAndRunnerLoseNobody`, `TestScenario_StreamGoesOnWithoutTheAPI`, `TestScenario_BrokenAnswerOfTheAI`.
- Yabancı `Origin` ve `Host`: `TestScenario_ForeignPagesAreRefused`.
- Koşulardan sonra kalan container, ağ ve volume sayısı 0.
