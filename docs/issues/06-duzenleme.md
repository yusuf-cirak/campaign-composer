# 06: Kitleyi ve metinleri düzeltme

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §5 (Talimatla düzeltme), §8; D8, D10, D11, D40, D48, D54

## Ne yapılacak

Pazarlamacı metni elle değiştirir veya kitle, SMS ve email kartlarına ayrı ayrı talimat yazar. Kanalları açıp kapatır.

## Önce bitmesi gerekenler

- [05: Metinler ekrana akar](05-icerik-uretimi.md)

## Dikkat

- Talimat, istekle aynı güvenlik kontrollerinden geçer.

## Kabul kriterleri

- [ ] Talimat kutusu **Düzenleme iste** ile açılır; kapatılıp açılınca yazılan metin durur (D50)
- [ ] Elle düzenleme hiçbir AI çağrısı yapmaz ve aynı kurallarla doğrulanır
- [ ] Metin talimatı yalnızca ilgili kanalı değiştirir
- [ ] Kitle talimatı sayıyı yeniler, metinleri korur ve desteklenmeyen koşul onayını sıfırlar
- [ ] Kitle talimatı istenen indirimi değiştirince metinlerin indirim uyarısı da güncellenir
- [ ] Kitle talimatı sayıyı 0'dan büyük yapınca eksik içerik üretilir
- [ ] Kanal anahtarı AI çağrısı yapmaz; eksik metin **Metni üret** ile tek çağrıda üretilir ve var olan metin değişmez
- [ ] Kapatılıp açılan kanalın metni aynen geri gelir
- [ ] Üretim sürerken kaydetme, talimat, anahtar ve başlatma düğmeleri kapalıdır, nedeni yazar ve yazılan metin korunur
- [ ] Kaydedilmemiş değişiklik varken başlatma ve o kartın talimatı kapalıdır
- [ ] Başarısız talimat önceki kural ve metni değiştirmez
- [ ] Üretim sürerken farklı key 409 alır, aynı key güncel durumu döner; ikisi de AI çağrısı yapmaz
- [ ] Başka kampanyada veya başka işlemde kullanılmış key 409 `invalid_key` alır
- [ ] Üretim bittikten sonra aynı key kayıtlı sonucu döner, yeni key aynı talimatla bile yeniden üretir
- [ ] Üretim sürerken elle düzenleme ve kanal değişikliği 409 alır
- [ ] River işi kalmamış üretimin kilidi en geç 2 dakikada açılır; geç gelen sonuç yazılmaz
- [ ] Eski `version` ile gelen değişiklik 409 alır; ekran güncel hali gösterir ve yazılan metni silmez. Aynı metin değişmişse iki hal de görünür ve pazarlamacı seçer
- [ ] Araya giren istek yüzünden satır değişmeyince doğru neden döner ve yazma tekrarlanmaz; `rejected` kampanya `not_editable` alır
- [ ] Test modunda her karttaki 2 örnek talimat çalışır; örnek dışı talimat 422 alır ve üretim satırı oluşmaz
- [ ] Test modunda örnekten oluşmamış kampanyada AI çağrısı gerektiren istek 422 alır
