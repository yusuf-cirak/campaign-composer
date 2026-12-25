# 09: Kampanyayı başlatma ve alıcıları hazırlama

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §6 (Başlatma, Hazırlama); D13, D15, D16, D18, D38, D40

## Ne yapılacak

Pazarlamacı Başlat'a basar. Kampanya sıraya girer, alıcılar hazırlanır ve hedef sayı ekranda görünür. Hiçbir aksaklık başlatılmış işi kaybetmez.

## Önce bitmesi gerekenler

- [05: Metinler ekrana akar](05-icerik-uretimi.md)

## Dikkat

- Bu ticket'ta mesaj gönderilmez; gönderimler `pending` kalır.
- Alıcılar `audience` modülünden sayfa sayfa alınır.

## Kabul kriterleri

- [ ] 20 eşzamanlı başlatma isteğinden tam biri başarılı olur, diğerleri 409 alır
- [ ] Geçersiz metin, onaysız desteklenmeyen koşul veya 0 kişi varken API de başlatmayı reddeder
- [ ] Hiç worker yokken başlatılan kampanya, worker açılınca kendiliğinden ilerler
- [ ] Hazırlama işi iki kez çalışınca gönderim sayısı değişmez
- [ ] Hazırlama yarıda öldürülünce en geç 6 dakikada yeniden başlar; kimse eksik veya çift olmaz
- [ ] Yalnızca o kanala izni olan müşteriler için gönderim oluşur
- [ ] Hazırlama 5 kez başarısız olursa kampanya nedeniyle birlikte `failed` olur; son denemede worker ölse bile
- [ ] Üretim ve başlatma aynı anda istenince yalnızca biri başarılı olur
- [ ] Başlatılmış kampanya düzenlenemez ve hangi key gelirse gelsin yeniden gönderilemez
