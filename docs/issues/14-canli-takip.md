# 14: Gönderimi canlı izleme

Status: done

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §7; D17, D26, D43, D44, D49, D51, D52

## Ne yapılacak

Pazarlamacı başlattığı kampanyanın hedef, teslim edilen, sonuç bekleyen, tekrar denenecek, bekleyen, atlanan, başarısız ve doğrulanamayan sayılarını canlı görür. Bekleyen kanalın nedenini ve ne zaman devam edeceğini okur.

## Önce bitmesi gerekenler

- [11: Gönderim sırasında değişen izinler](11-izin-degisimi.md)
- [12: Provider hataları ve tekrar deneme](12-provider-hatalari.md)

## Dikkat

- Sayılar her zaman DB'den okunur; worker'dan `api`'ye bildirim yoktur.

## Kabul kriterleri

- [x] 3.000 SMS ve 5.000 email'lik kampanyada sayılar yenileme yapmadan ilerler
  - `TestTracking_ScreenFollowsALargeCampaign`
- [x] Ekrandaki son sayılar DB ile aynıdır
  - `TestTracking_ScreenFollowsALargeCampaign`
- [x] Sekme yenilenince veya bağlantı kopunca güncel sayılar görünür
  - `TestTracking_ScreenFollowsALargeCampaign`; `use-campaign-live.test.tsx`: "reconnects by itself after a 502…"
- [x] Yoldaki eski API yanıtı, canlı bağlantıdan gelen yeni sayıları ezmez
  - `use-campaign-live.test.tsx`: "an older API answer never replaces a newer streamed state"
- [x] Üç başarısız bağlantı denemesinden sonra sayılar API'den güncellenir; susan bağlantı 35 saniyede yenilenir
  - `use-campaign-live.test.tsx`: "reads the API after three failures…", "replaces a connection that went silent"
- [x] Sayılar en geç 2 saniyede güncellenir
  - `TestTracking_FiveTabsShareOneRead`
- [x] "Sonuç bekleniyor" ile "Teslim edildi" ayrı görünür
  - `tracking.test.tsx`: "the numbers add up…"
- [x] Hazırlama bitince durum sayılarının toplamı her an hedefe eşittir; `sending` ve `unknown` satırlar "Sonuç bekleniyor" sayısındadır
  - `TestTracking_ScreenFollowsALargeCampaign`
- [x] Durumlar renkler kapalıyken de ayrılır
  - `tracking.test.tsx`: "every status has its own shape"
- [x] Tamamlanmış kampanyada sonuç bekleyenler yazılır ve sayılar güncellenmeye devam eder
  - `tracking.test.tsx`: "finished with results still coming…"; `TestTracking_ScreenFollowsALargeCampaign`
- [x] Atlanan ve başarısız sayıları nedenlerine göre ayrılır
  - `tracking.test.tsx`: "reasons the screen does not know…"; `TestCancel_StopsOneChannelForGood`
- [x] 429'da kanalın durduğu ve kalan süre görünür
  - `TestErrors_ScreenShowsWhyAChannelWaits`; `tracking.test.tsx`: "countdowns use the server clock…"
- [x] Aynı kampanyayı 5 sekme izlerken DB'ye saniyede en fazla 1 sayaç sorgusu gider
  - `TestTracking_FiveTabsShareOneRead`
- [x] SMS ve email sayıları ayrı görünür; kampanya ancak seçili bütün kanallar tamamlanınca "Tamamlandı" olur
  - `TestTracking_ScreenFollowsALargeCampaign`
- [x] Her kanalın durumu, çubuğu ve sayıları kendi kartındadır; 360 px genişlikte yatay taşma olmaz
  - Gerçek tarayıcıda, `docker compose` ortamında gözle bakıldı (2026-12-27): 360 px genişlikte yatay taşma yok
- [x] Postgres 10 saniyeden uzun kapalı kalınca ekran bağlantının koptuğunu yazar, geri gelince sayılar kendiliğinden güncellenir
  - `TestTracking_ScreenLearnsThatTheDatabaseIsGone`; `tracking.test.tsx`: "a lost connection keeps the numbers with their time"
- [x] Okumayan istemcinin akışı kapanır ve diğer izleyicileri yavaşlatmaz
  - `TestTracking_ClientThatDoesNotReadIsDropped`
- [x] Bir kimliğin 21. akışı 429 alır
  - `TestLive_StreamsPerOwnerAreLimited`
- [x] Farklı kişi sayısı başlıkta görünür ve gönderim sürerken değişmez
  - `TestTracking_ScreenFollowsALargeCampaign`
