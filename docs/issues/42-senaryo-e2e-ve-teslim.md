# 42: Uçtan uca koşular ve README

Status: ready-for-agent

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

- [ ] Kesintide ölen worker, 30 saniyelik `api` ölümü ve bozuk AI yanıtı ✓ verir; ✗ ve "denenmedi" testi düşürür ve nedenini yazar
- [ ] İlk koşuda `runner` öldürülür, koşu yine ✓ ile biter
- [ ] Yabancı `Origin` ve `Host` nginx üzerinden de reddedilir
- [ ] Test bitince container, ağ ve volume kalmaz
- [ ] Süre ölçülür ve README'ye yazılır; hedef en çok 12 dakika
- [ ] README senaryo modunu, `gate`'in Docker yetkisini ve riskini, `SCC_DOCKER_SOCKET` ile kapatmayı ve soket bağlanamazsa gereken komutu yazar
- [ ] README'deki servis çizimi ve bilinen sınırlar günceldir
- [ ] `make test`, `make test-e2e` ve `make lint` geçer
