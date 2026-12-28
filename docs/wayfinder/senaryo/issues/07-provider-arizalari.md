# Provider arızalarının birleştirilmesi

Type: grilling
Status: resolved
Blocked by: 03

## Question

Mock provider'ın bugünkü `POST /admin/scenario` sözleşmesi koşulara yeter mi?

- Bugün yanıtlar bir kez kullanılan listedir. Koşu ise "30 saniye boyunca 503" veya "sırayla 429 ve 500" ister. Süreli ve sıralı arıza nasıl tanımlanır?
- Worker, `api` veya mock provider aynı anda ölürken bu tanım nasıl korunur? Mock yeniden açılınca senaryoyu unutur.
- Webhook (geç, çift, sırasız, kayıp) ve kişi sonuçları aynı koşuda nasıl birleşir?
- Koşu bitince veya yarıda kalınca rastgele akışa dönüş nasıl garanti edilir? Kampanyanın bekleyen kişileri kaldıysa ne olur?
- D59 korunur: mock provider uygulama kodunu paylaşmaz ve `/admin` dışarı açılmaz.
- Yönetici ölürse süresi dolan provider arızası kendiliğinden biter mi? Öneri: Docker kapısındaki gibi süreyi arızayı uygulayan taraf sayar.

"Worker'ın ölüm anını yakalama" kararından gelenler:

- Provider isteği **kabul etmeden** ve **kabul ettikten sonra** bekletebilmeli, yönetici "bırak" diyebilmelidir. Kabul etmeden beklerken bağlantı koparsa isteği kabul etmemelidir. Bugün yalnızca kabul edip hiç yanıt vermeme (`no_reply`) var.
- Yönetici "istek geldi, bekliyor" bilgisini ve hangi `batch_id` olduğunu nasıl öğrenir?

"Koşunun kaydı ve olay akışı" kararından gelenler:

- Arızanın kimliği ve kesin bitiş saati vardır; aynı kimlik ikinci kez etki etmez.
- Yönetici arızanın başlayıp bittiğini, ilk 429/503/500 yanıtını ve provider'a sorulan soruları provider'dan okuyabilmelidir.

## Answer

Kullanıcı 28 Aralık 2026'da onayladı.

Bugünkü sözleşme yetmez: yanıt listesi istek başına tükenir, süre bilmez. "Çok geç işleme" ve kabul etmeden bekletme hiç yoktur.

1. **Tek plan:** Yönetici koşunun bütün provider arızalarını tek planda yollar. Her arıza kimlik, kanal, tür, başlangıç ve bitiş saati taşır; süreyi provider sayar. Aynı plan ikinci kez gelirse hiçbir şey değişmez. Testlerin kullandığı eski liste (`POST /admin/scenario`) aynen kalır.
2. **Üst üste gelen yanıt arızaları** istek istek sırayla döner (429, 503, 500, yine 429). Ayrı zaman dilimleri seçilmedi: 503'ten sonra bekleyen kanal, sonraki arızanın dilimini hiç istek yollamadan geçirebilir.
3. **Ulaşılamama:** Provider süreci açık kalır, bu sürede `/v1` için yeni bağlantıları reddeder ve webhook yollamaz. Kayıtlar bellekte kalır, Docker'a dokunulmaz. Uygulama kurulamayan bağlantıyı "gitmedi" sayar (`provider/client.go`, `GotConn`). `/admin` ayrı bir porttadır ve açık kalır. "Öldürülen servise asılı kalan bağlantılar" araştırması farklı bir sonuç verirse bu madde yeniden sorulur.
4. **Rastgele hatalar** koşu boyunca iki kanalda da kapalıdır; saniyede 100 kişilik sınır açık kalır. Arızalar o sırada gönderilen diğer kampanyaları da etkiler, ekrandaki uyarı bunu yazar.
5. **Rastgele akışa dönüş:** Planın son saati koşunun süre sınırıdır, provider o saatte kendiliğinden döner. Koşu biterse veya durdurulursa yönetici planı hemen siler. Bekleyen kişiler rastgele akışla gönderilmeye devam eder.
6. **Kişi arızası** süreye değil sayıya bağlıdır: arıza başladıktan sonra gelen ilk N kişi. Sabit hat, STOP ve spam 10; telefon kapalı 100 kişidir (50'si ilk tekrarda açılır, 50'si hiç açılmaz). Bir kişi en fazla bir kişi arızası alır.
7. **Webhook arızaları** kişi sonuçlarından bağımsızdır; geç, çift ve sırasız birleşebilir. "Sırasız" yalnızca email'de seçilir, çünkü SMS'te kişi başına tek sonuç gelir.
8. **İsteği bekletme:** Kabul etmeden bekletilen istek yalnızca yönetici "bırak" derse kabul edilir. Bağlantı koparsa veya süre dolarsa düşer, kaydedilmez. Yönetici bekleyen isteği ve `batch_id` değerini provider'ın durum adresinden okur. Uygulama 10 saniyede vazgeçer; worker o sürede öldürülemezse sonuç "denenmedi" olur.
9. **Çok geç işleme:** Provider isteği yanıtsız bırakır, aynı kişiler (`delivery_id`) yeniden gönderilince eski isteği de kabul eder. Tekrar gelmezse arıza biterken kabul eder.
10. **Provider beklenmedik şekilde yeniden başlarsa** koşu durur, kanıtı kaybolan sözler "denenmedi" olur. Provider açılış kimliğini bildirir. Plan yeniden yüklenmez, çünkü eksik kayıt yanlış ✓ veya ✗ üretir.

D59 korunur: mock provider uygulamanın kodunu paylaşmaz, `/admin` dışarı açılmaz.
