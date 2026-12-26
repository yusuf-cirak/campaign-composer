# 04: İstekten kitle sayısına

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §4, §5, §8; D2, D3, D4, D9, D10, D12, D23, D27, D37, D40, D48, D58, D60

## Ne yapılacak

Pazarlamacı örnek bir istek yazar. Ekranda segment kuralının Türkçe açıklaması, kanallar ve kanal başına kişi sayısı görünür. Test modunda mock LLM ile çalışır.

## Önce bitmesi gerekenler

- [03: 10.000 müşteri ve hazır kitleler](03-seed-ve-katalog.md)
- [23: Ekran yeni API sözleşmesine geçer](23-web-yeni-sozlesme.md)

## Dikkat

- AI üretimi ilk kez burada River işi olarak kurulur: üretim satırı, kilit ve ham yanıtın saklanması. Canlı akış 05'tedir.
- LLM interface'i ve mock hali bu ticket'ta kurulur; gerçek LLM 07'dedir.
- Kuralın Türkçe açıklamasını AI değil backend üretir.

## Kabul kriterleri

- [ ] İstanbul örneği beklenen müşterileri seçer; ekrandaki sayı SQL ile hesaplanan sayıya eşittir
- [ ] VE, VEYA, tersleme, `within_days`, `where`, `count` ve `sum` her biri testlidir
- [ ] Aynı olaya ait olmayan iki özellik tek olay gibi eşleşmez
- [ ] Hiç olayı olmayan müşteri, `count = 0` koşuluna ve terslenmiş koşula uyar
- [ ] 10×10'luk en büyük kuralın sayım süresi 10.000 müşteride ölçülür ve [ADR 0001](../adr/0001-davranis-verisi-jsonb.md) ile karşılaştırılır
- [ ] Katalog dışı alan, yanlış tip, sınır dışı değer ve boş kural reddedilir
- [ ] Değerin içine yazılan SQL parçası parametre olarak kalır ve hiçbir şey çalıştırmaz
- [ ] Geçersiz kuralda tam bir düzeltme çağrısı yapılır, ikincisi yapılmaz
- [ ] Kampanya olmayan istek nedeniyle birlikte reddedilir
- [ ] Desteklenmeyen koşul ekranda uyarı olarak görünür ve onay ister
- [ ] Sayı 0 ise bu açıkça yazılır ve başlatma kapalıdır; yalnızca bir kanal 0 ise ekran o kanalı kapatmayı önerir
- [ ] Test modunda örnek dışı istek 422 alır, hiçbir satır veya iş oluşmaz; ekran yazılanı korur ve yalnızca örneklerin çalıştığını açıklar
- [ ] Ekrandaki her örnek istek `GET /api/meta` yanıtından gelir ve test modunda çalışır; tıklamak yalnızca kutuyu doldurur
- [ ] Farklı kişi sayısı, iki kanaldan da mesaj alacak kişiyi bir kez sayar ve SQL ile hesaplanan sayıya eşittir
- [ ] Geçmiş listesinde isteğin başı, tarih ve saat, kanallar ve durum görünür; liste kitle sorgusu çalıştırmaz
- [ ] Aynı `Idempotency-Key` ile gelen 20 eşzamanlı istek tek kampanya ve tek AI üretimi oluşturur
- [ ] Kampanyanın ID'si gelen key'dir; UUIDv7 olmayan key reddedilir
- [ ] Üretim sürerken aynı key ile gelen istek 200 ve aynı kampanyayı döner
- [ ] Yanıt ve istek örnekleri iki tarafın testinde de okunur; adı değişen alan testi düşürür (D60)
- [ ] 2.000 karakterlik istek kabul edilir, 2.001 karakterlik istek 400 alır
- [ ] Başka kimliğin key'i kullanılınca kampanya hakkında bilgi dönmez
- [ ] Cevabı kaybolan istek aynı key ile tekrarlanınca aynı kampanya açılır
- [ ] Üretim satırı veya River işi yazılamazsa ikisi de oluşmaz
- [ ] `api` üretim sırasında öldürülünce üretim tamamlanır ve ikinci AI çağrısı yapılmaz
- [ ] `worker` ham yanıt kaydedildikten sonra öldürülünce sonuç yeni AI çağrısı olmadan yazılır
- [ ] `worker` AI yazarken öldürülünce AI yalnızca bir kez daha çağrılır; o da yarıda kalırsa üretim `failed` olur
- [ ] Bozuk AI çıktısındaki telefon ve email loglarda, span'lerde ve River'ın hata kaydında bulunmaz (D58)
- [ ] Başka kimliğin kampanyası 404 döner
