# 26: Gönderim turunun adımları use case'e taşınır

Status: ready-for-agent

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

- [ ] Son kontrol, tur sonucu ve yarım kalan batch'in adımları `application/delivery` içindedir
- [ ] Kilit sırasını bozan adım, eksik kapanış kontrolü ve yazılmayan sayaç transaction'ı geri aldırır
- [ ] `Transact` gövdesinde metodun alıcısı kullanılınca test düşer
- [ ] Bekleme süresi, hata serisi ve sıradaki işin anı veritabanı olmadan sınanır
- [ ] Tur sonucunun sorgu sayısı artmaz; sorgu sayısı ve süre bu ticket'a yazılır
- [ ] `make test-go` ve `make lint` geçer
