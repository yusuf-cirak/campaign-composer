# 24: API ve veritabanı JSON biçimleri ayrılır

Status: done

**Kaynak:** D38; [Veritabanı ve API'nin ortak JSON biçimi](../wayfinder/mimari/issues/09-ortak-json.md)

## Ne yapılacak

API yanıtı `domain` tiplerini gömmez, kendi tiplerini kullanır. JSONB kolonlarının biçimini bir test sabitler.

## Önce bitmesi gerekenler

Yok.

## Dikkat

- HTTP API, tablolar ve gönderim davranışı değişmez.

## Kabul kriterleri

- [x] `view.go` içinde `BlockedCount`, `Pause`, `Issue`, `SMSContent` ve `EmailContent` API yanıtının parçası değildir (`view.go` bu tipleri yalnızca kendi tiplerine çevirmek için okur)
- [x] API sözleşme örnekleri değişmeden geçer (`TestContract_ResponseExamples`)
- [x] `Brief`, `Rule`, `RecipientCounts` veya `EmailContent` içinde bir alanın JSON adı değişince test düşer (`TestStoredJSON_KeepsItsShape`)
- [x] `make test-go` ve `make lint` geçer
