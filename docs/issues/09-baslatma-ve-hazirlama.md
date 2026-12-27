# 09: Kampanyayı başlatma ve alıcıları hazırlama

Status: done

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §6 (Başlatma, Hazırlama); D13, D15, D16, D18, D38, D40, D48, D54, D55

## Ne yapılacak

Pazarlamacı Başlat'a basar. Kampanya sıraya girer, alıcılar hazırlanır ve hedef sayı ekranda görünür. Hiçbir aksaklık başlatılmış işi kaybetmez.

## Önce bitmesi gerekenler

- [05: Metinler ekrana akar](05-icerik-uretimi.md)

## Dikkat

- Bu ticket'ta mesaj gönderilmez; gönderimler `pending` kalır.
- Hazırlamanın bütün yazmaları tek transaction'dadır.

## Kabul kriterleri

- [x] 20 eşzamanlı başlatma isteğinden tam biri başarılı olur, diğerleri 409 alır
  - `TestLaunch_TwentyRequestsLaunchOnce`
- [x] Geçersiz metin, onaysız desteklenmeyen koşul veya seçili bir kanalda 0 kişi varken API de başlatmayı 422 `not_launchable` ile reddeder
  - `TestLaunch_RefusesAnUnfinishedCampaign`
- [x] Hazırlama bitince `unique_recipient_count`, `deliveries` satırlarındaki farklı müşteri sayısına eşittir
  - `TestPrepare_WritesTheAudienceOnceAWorkerIsThere`
- [x] Kontrol adımı kanal başına kişi sayısını, farklı kişi sayısını, ret metni dahil son metinleri ve uyarıları gösterir (D50)
  - ekran: `review shows the numbers, the final texts and every warning`
- [x] Onay penceresi kanal başına kişi sayısını ve mesajın geri alınamayacağını gösterir; **Kontrole geç** düğmesine çift tıklamak gönderimi başlatmaz
  - ekran: `double clicking to the review never launches; the dialog starts on cancel`, `a double click on send launches once`
- [x] Başlatma yanıtı kaybolunca ekran kampanyanın gerçek durumunu gösterir; başlatma otomatik tekrarlanmaz
  - ekran: `a lost launch answer shows what really happened, without a second launch`, `a launch that never arrived is reported and not repeated`
- [x] Hiç worker yokken başlatılan kampanya, worker açılınca kendiliğinden ilerler
  - `TestPrepare_WritesTheAudienceOnceAWorkerIsThere`
- [x] Hazırlama işi iki kez çalışınca gönderim sayısı değişmez
  - `TestPrepare_CopiesOfTheJobWriteOnce`
- [x] Hazırlama yarıda öldürülünce en geç 6 dakikada yeniden başlar; kimse eksik veya çift olmaz
  - `TestPrepare_KilledHalfwayLeavesNothingAndStartsAgain`: iş 5 dakikalık süresini 1 saniye geçince kurtarılır, River 30 saniyede bir bakar
- [x] Hazırlama yarıda öldürülünce geriye hiçbir gönderim, kanal veya sayaç satırı kalmaz
  - `TestPrepare_KilledHalfwayLeavesNothingAndStartsAgain`
- [x] Hazırlamanın iki kopyası aynı anda çalışınca ikincisi hiçbir şey yazmadan çıkar
  - `TestPrepare_CopiesOfTheJobWriteOnce`
- [x] Başlatmadan sonra herkes bir kanalın iznini kapatırsa o kanal hedef 0 ile `completed` olur; bütün kanallar öyleyse kampanya da `completed` olur
  - `TestPrepare_ChannelsWithoutPeopleAreComplete`
- [x] Hazırlama süresi 10.000 müşteri ve gerçek segment kuralıyla ölçülür
  - `TestPrepare_TenThousandCustomers`: 66 ms, [ADR 0028](../adr/0028-kilit-sirasi.md)
- [x] Yalnızca o kanala izni olan müşteriler için gönderim oluşur
  - `TestPrepare_WritesTheAudienceOnceAWorkerIsThere`
- [x] Hazırlama 5 kez başarısız olursa kampanya nedeniyle birlikte `failed` olur; son denemede worker ölse bile
  - `TestPrepare_GivesUpAfterFiveAttempts` (hata ve ölen worker)
- [x] Üretim ve başlatma aynı anda istenince yalnızca biri başarılı olur
  - `TestLaunch_AndAGenerationNeverBothStart`
- [x] Başlatılmış kampanya düzenlenemez ve hangi key gelirse gelsin yeniden gönderilemez
  - `TestLaunch_ClosesEveryChange`
- [x] `queued`, `sending`, `completed` ve `failed` kampanyada bütün düzenleme istekleri 409 alır; kural ve metin değişmez
  - `TestLaunch_ClosesEveryChange`
- [x] Hazırlama bitince kampanya, `expanded_at` ile aynı anda `sending` olur
  - `TestPrepare_WritesTheAudienceOnceAWorkerIsThere`: ikisi tek `UPDATE` ile yazılır
- [x] Hazırlaması başarısız olmuş kampanyada, eski bir başarısız üretim için gelen **Tekrar dene** 409 alır ve AI çağrılmaz
  - `TestPrepare_GivesUpAfterFiveAttempts`

## Comments

- Kanalın gönderim işini açan adım 10'da eklenir, çünkü o işin worker'ı orada yazılır.
