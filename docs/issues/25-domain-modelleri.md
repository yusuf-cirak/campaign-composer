# 25: Yazılan her tablonun modeli olur

Status: done

**Kaynak:** D54; [Domain'in kavramları](../wayfinder/mimari/issues/02-domain-kavramlari.md), [Klasör ve paket düzeni](../wayfinder/mimari/issues/06-klasor-duzeni.md)

## Ne yapılacak

`domain` dosyaları kavrama göre ayrılır, eksik modeller eklenir ve onları yazan kod bu modelleri kullanır.

## Önce bitmesi gerekenler

- [24](24-json-bicimleri.md)

## Dikkat

- HTTP API, tablolar ve gönderim davranışı değişmez.
- Kararı bugün SQL'de olan kurallar bu ticket'ta taşınmaz.

## Kabul kriterleri

- [x] `Consent`, `AddressBlock`, `AIBudget`, `WebhookEvent`, `Customer` ve `Behavior` `domain`'dedir ve ilgili yazma kodu onları kullanır (Seed'in ürettiği kişiler taşımadan önce ve sonra aynı; `TestBehavior_CheckGuardsWrites`)
- [x] Katalogdaki tür `BehaviorType` adını alır
- [x] `domain`'de modeli olmayan yeni bir tablo eklenince test düşer (`TestModels_EveryTableHasOne`, fazladan bir tabloyla düştüğü görüldü)
- [x] İzin, kapalı adres, "kapalıları da dene" ve kural uyumunun bütün birleşimlerinde sayım, hazırlama ve son kontrol aynı kişileri seçer (`TestAudience_EveryStepSelectsTheSamePeople`, hazırlama ve son kontrol ayrı ayrı bozulunca düştüğü görüldü)
- [x] `make test-go` ve `make lint` geçer
