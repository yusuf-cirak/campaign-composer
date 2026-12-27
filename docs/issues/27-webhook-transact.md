# 27: Webhook ve kontrol sonuçları use case'e taşınır

Status: ready-for-agent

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

- [ ] Webhook ve kontrol yanıtının adımları `application/delivery` içindedir
- [ ] `domain` içinde provider kodu kalmaz
- [ ] Bir batch'in tümünün aynı nedenle başarısız olduğuna `domain` karar verir ve bu veritabanı olmadan sınanır
- [ ] Sorgu sayısı artmaz; sorgu sayısı ve süre bu ticket'a yazılır
- [ ] `make test-go` ve `make lint` geçer
