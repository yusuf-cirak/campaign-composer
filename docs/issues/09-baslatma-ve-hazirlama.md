# 09: Kampanyayı başlatma ve alıcıları hazırlama

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §6 (Başlatma, Hazırlama); D13, D15, D16, D18, D38, D40, D48, D54, D55

## Ne yapılacak

Pazarlamacı Başlat'a basar. Kampanya sıraya girer, alıcılar hazırlanır ve hedef sayı ekranda görünür. Hiçbir aksaklık başlatılmış işi kaybetmez.

## Önce bitmesi gerekenler

- [05: Metinler ekrana akar](05-icerik-uretimi.md)

## Dikkat

- Bu ticket'ta mesaj gönderilmez; gönderimler `pending` kalır.
- Hazırlamanın bütün yazmaları tek transaction'dadır.

## Kabul kriterleri

- [ ] 20 eşzamanlı başlatma isteğinden tam biri başarılı olur, diğerleri 409 alır
- [ ] Geçersiz metin, onaysız desteklenmeyen koşul veya seçili bir kanalda 0 kişi varken API de başlatmayı 422 `not_launchable` ile reddeder
- [ ] Hazırlama bitince `unique_recipient_count`, `deliveries` satırlarındaki farklı müşteri sayısına eşittir
- [ ] Kontrol adımı kanal başına kişi sayısını, farklı kişi sayısını, ret metni dahil son metinleri ve uyarıları gösterir (D50)
- [ ] Onay penceresi kanal başına kişi sayısını ve mesajın geri alınamayacağını gösterir; **Kontrole geç** düğmesine çift tıklamak gönderimi başlatmaz
- [ ] Başlatma yanıtı kaybolunca ekran kampanyanın gerçek durumunu gösterir; başlatma otomatik tekrarlanmaz
- [ ] Hiç worker yokken başlatılan kampanya, worker açılınca kendiliğinden ilerler
- [ ] Hazırlama işi iki kez çalışınca gönderim sayısı değişmez
- [ ] Hazırlama yarıda öldürülünce en geç 6 dakikada yeniden başlar; kimse eksik veya çift olmaz
- [ ] Hazırlama yarıda öldürülünce geriye hiçbir gönderim, kanal veya sayaç satırı kalmaz
- [ ] Hazırlamanın iki kopyası aynı anda çalışınca ikincisi hiçbir şey yazmadan çıkar
- [ ] Başlatmadan sonra herkes bir kanalın iznini kapatırsa o kanal hedef 0 ile `completed` olur; bütün kanallar öyleyse kampanya da `completed` olur
- [ ] Hazırlama süresi 10.000 müşteri ve gerçek segment kuralıyla ölçülür
- [ ] Yalnızca o kanala izni olan müşteriler için gönderim oluşur
- [ ] Hazırlama 5 kez başarısız olursa kampanya nedeniyle birlikte `failed` olur; son denemede worker ölse bile
- [ ] Üretim ve başlatma aynı anda istenince yalnızca biri başarılı olur
- [ ] Başlatılmış kampanya düzenlenemez ve hangi key gelirse gelsin yeniden gönderilemez
- [ ] `queued`, `sending`, `completed` ve `failed` kampanyada bütün düzenleme istekleri 409 alır; kural ve metin değişmez
- [ ] Hazırlama bitince kampanya, `expanded_at` ile aynı anda `sending` olur
- [ ] Hazırlaması başarısız olmuş kampanyada, eski bir başarısız üretim için gelen **Tekrar dene** 409 alır ve AI çağrılmaz
