# 06: Kitleyi ve metinleri düzeltme

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §5 (Talimatla düzeltme), §8; D8, D10, D11, D40

## Ne yapılacak

Pazarlamacı metni elle değiştirir veya kitle, SMS ve email kartlarına ayrı ayrı talimat yazar. Kanalları açıp kapatır.

## Önce bitmesi gerekenler

- [05: Metinler ekrana akar](05-icerik-uretimi.md)

## Dikkat

- Talimat, istekle aynı güvenlik kontrollerinden geçer.

## Kabul kriterleri

- [ ] Elle düzenleme hiçbir AI çağrısı yapmaz ve aynı kurallarla doğrulanır
- [ ] Metin talimatı yalnızca ilgili kanalı değiştirir
- [ ] Kitle talimatı sayıyı yeniler, metinleri korur ve desteklenmeyen koşul onayını sıfırlar
- [ ] Kitle 0'dan büyük olunca eksik içerik üretilir
- [ ] Başarısız talimat önceki kural ve metni değiştirmez
- [ ] Üretim sürerken gelen istek, key aynı da olsa farklı da olsa 409 alır ve AI çağrısı yapmaz
- [ ] Üretim bittikten sonra aynı key kayıtlı sonucu döner, yeni key aynı talimatla bile yeniden üretir
- [ ] Üretim sürerken elle düzenleme ve kanal değişikliği 409 alır
- [ ] `api` üretim ortasında öldürülünce kilit süresi dolunca açılır; geç gelen sonuç yazılmaz
- [ ] Eski `version` ile gelen değişiklik 409 alır ve ekran güncel hali gösterir
