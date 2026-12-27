# 24: API ve veritabanı JSON biçimleri ayrılır

Status: ready-for-agent

**Kaynak:** D38; [Veritabanı ve API'nin ortak JSON biçimi](../wayfinder/mimari/issues/09-ortak-json.md)

## Ne yapılacak

API yanıtı `domain` tiplerini gömmez, kendi tiplerini kullanır. JSONB kolonlarının biçimini bir test sabitler.

## Önce bitmesi gerekenler

Yok.

## Dikkat

- HTTP API, tablolar ve gönderim davranışı değişmez.

## Kabul kriterleri

- [ ] `view.go` içinde `BlockedCount`, `Pause`, `Issue`, `SMSContent` ve `EmailContent` API yanıtının parçası değildir
- [ ] API sözleşme örnekleri değişmeden geçer
- [ ] `Brief`, `Rule`, `RecipientCounts` veya `EmailContent` içinde bir alanın JSON adı değişince test düşer
- [ ] `make test-go` ve `make lint` geçer
