# 09: Kampanyayı başlatma ve alıcıları hazırlama

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §6 (Başlatma, Hazırlama); D13, D15, D16, D18, D38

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
- [ ] NATS kapalıyken başlatılan kampanya, NATS açılınca kendiliğinden ilerler
- [ ] Aynı başlatma olayı iki kez gelince gönderim sayısı değişmez
- [ ] Hazırlama yarıda öldürülüp tekrarlanınca kimse eksik veya çift olmaz
- [ ] Yalnızca o kanala izni olan müşteriler için gönderim oluşur
- [ ] Hazırlama 5 kez başarısız olursa kampanya nedeniyle birlikte `failed` olur
- [ ] Başlatılmış kampanya düzenlenemez
