# 25: Yazılan her tablonun modeli olur

Status: ready-for-agent

**Kaynak:** D54; [Domain'in kavramları](../wayfinder/mimari/issues/02-domain-kavramlari.md), [Klasör ve paket düzeni](../wayfinder/mimari/issues/06-klasor-duzeni.md)

## Ne yapılacak

`domain` dosyaları kavrama göre ayrılır, eksik modeller eklenir ve onları yazan kod bu modelleri kullanır.

## Önce bitmesi gerekenler

- [24](24-json-bicimleri.md)

## Dikkat

- HTTP API, tablolar ve gönderim davranışı değişmez.
- Kararı bugün SQL'de olan kurallar bu ticket'ta taşınmaz.

## Kabul kriterleri

- [ ] `Consent`, `AddressBlock`, `AIBudget`, `WebhookEvent`, `Customer` ve `Behavior` `domain`'dedir ve ilgili yazma kodu onları kullanır
- [ ] Katalogdaki tür `BehaviorType` adını alır
- [ ] `domain`'de modeli olmayan yeni bir tablo eklenince test düşer
- [ ] İzin, kapalı adres, "kapalıları da dene" ve kural uyumunun bütün birleşimlerinde sayım, hazırlama ve son kontrol aynı kişileri seçer
- [ ] `make test-go` ve `make lint` geçer
