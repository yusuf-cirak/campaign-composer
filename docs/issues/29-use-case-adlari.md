# 29: Klasöre bakan, uygulamanın ne yaptığını görür

Status: done

**Kaynak:** D38; [Use case'lerin biçimi ve adları](../wayfinder/mimari/issues/05-use-case-bicimi.md)

## Ne yapılacak

Her use case "fiil + nesne" adını ve kendi dosyasını alır. Okuyan tip yazandan ayrılır.

## Önce bitmesi gerekenler

- [28](28-hazirlama-iptal-transact.md)

## Dikkat

- Davranış değişmez; yalnızca ad, dosya ve interface sınırı değişir.
- `prompt` hiçbir loga girmez.

## Kabul kriterleri

- [x] Use case adları ve dosyaları karar ticket'ındaki tabloya uyar
- [x] `campaign.Reader` okur, `campaign.Service` yalnızca değiştirir (`reader.go`, `campaign.go`)
- [x] Her tip yalnızca kullandığı store metotlarını ister (`campaign.ReadStore`, `composer.GeneratorStore`)
- [x] `docs/design/backend.md` son koda uyar
- [x] `make test`, `make test-e2e` ve `make lint` geçer
