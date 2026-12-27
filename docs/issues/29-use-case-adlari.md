# 29: Klasöre bakan, uygulamanın ne yaptığını görür

Status: ready-for-agent

**Kaynak:** D38; [Use case'lerin biçimi ve adları](../wayfinder/mimari/issues/05-use-case-bicimi.md)

## Ne yapılacak

Her use case "fiil + nesne" adını ve kendi dosyasını alır. Okuyan tip yazandan ayrılır.

## Önce bitmesi gerekenler

- [28](28-hazirlama-iptal-transact.md)

## Dikkat

- Davranış değişmez; yalnızca ad, dosya ve interface sınırı değişir.
- `prompt` hiçbir loga girmez.

## Kabul kriterleri

- [ ] Use case adları ve dosyaları karar ticket'ındaki tabloya uyar
- [ ] `campaign.Reader` okur, `campaign.Service` yalnızca değiştirir
- [ ] Her tip yalnızca kullandığı store metotlarını ister
- [ ] `docs/design/backend.md` son koda uyar
- [ ] `make test`, `make test-e2e` ve `make lint` geçer
