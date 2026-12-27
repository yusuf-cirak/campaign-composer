# 28: Hazırlama, iptal ve kapanış use case'e taşınır

Status: ready-for-agent

**Kaynak:** D38, D54, D55; [Taşıma sırası](../wayfinder/mimari/issues/11-tasima-sirasi.md)

## Ne yapılacak

Son akışlar da `Transact` kullanır. Kampanyanın bitişine `Campaign` karar verir ve eski yardımcılar silinir.

## Önce bitmesi gerekenler

- [27](27-webhook-transact.md)

## Dikkat

- HTTP API, tablolar ve gönderim davranışı değişmez.
- Hazırlama ve iptalde satırlar Go'ya yüklenmez, toplu SQL kalır.

## Kabul kriterleri

- [ ] Hazırlama, kanal iptali ve bekleyenleri bitirmenin adımları `application/delivery` içindedir
- [ ] Açık kanalın tanımı SQL'de tekrar edilmez
- [ ] `postgres` içinde eski akış yardımcıları kalmaz; SQL dosyaları tabloya göre adlandırılır
- [ ] 5.000 kişilik hazırlamanın sorgu sayısı artmaz; sorgu sayısı ve süre bu ticket'a yazılır
- [ ] `make test-e2e` geçer
- [ ] `make test-go` ve `make lint` geçer
