# Canlı takip ekranı

Type: task
Status: resolved
Blocked by: 09

## Question

Gönderimin sayıları, nedenleri ve durdurma kararları.

**Kaynak:** D43, D44, D49, D51, D52; spec §7; [seçilen taslak](06-takip-taslaklari.md)

## Kabul kriterleri

- [x] Bütün takip senaryoları 1366, 768 ve 360 px genişlikte okunur, yatay taşma olmaz
- [x] Durum sayılarının toplamı her güncellemede hedefe eşittir; değilse test kırılır
- [x] Durumlar renkler kapalıyken ayrılır
- [x] Telefonda durdurulan kanal kaydırmadan görünür; kanal satırına dokununca karar düğmeleri görünür olur
- [x] **Durdur**, **Devam et** ve **Bitir** onay ister; istek sürerken ikinci kez gönderilmez; 409'da güncel durum görünür
- [x] **Bitir** penceresindeki kişi sayısı pencere açıkken de güncel kalır
- [x] Karar süresi ve 429 geri sayımı sunucunun verdiği bitiş anından hesaplanır; gizli sekmeden dönünce doğrudur
- [x] Bağlantı kopunca sayılar saatiyle kalır ve gönderimin sürdüğü yazılır
- [x] Tek kanallı kampanyada kanal satırı ve boş ikinci kart görünmez

## Answer

Ekran `web/src/components/tracking/`, durum ve neden metinleri `web/src/lib/delivery.ts` içindedir.

- **Test:** Kriterler `web/src/tracking.test.tsx` içindedir. 193 test container'daki Chromium'da geçti; bütün takip senaryoları 1366, 768, 360 ve 320 px'de ölçülür.
- **Eski durum atılır.** Ekrandakinden önce okunmuş durum yazılmaz (D52). `server_time` bu yüzden DB'den okuma anıdır.
- **Onay penceresi, açıldığı andaki kanal durumuna bağlıdır.** Kanal bu arada değişirse pencere kapanır ve nedeni yazar. Kişi sayısı pencere açıkken güncellenir.
- **Karar süresi dolunca** düğmeler kalkar ve gönderimin bitirildiği yazar.
- **Bilinmeyen neden kodları** "Diğer nedenler" altında toplanır, kişi kaybolmaz.
- **Sahte API** gönderimi saniye saniye ilerletir; durdurma, sürdürme ve bitirmeyi kanalın durumuna göre kabul eder veya 409 döner. Başlatılan kampanya da takip ekranında ilerler.
- **Backend işleri:** [backend-notes.md](../../../design/backend-notes.md).

Sınırlar:

- Sayılar kısa pencerede sayfayı kaydırır; bütün ekranın tek pencereye sığması yalnızca hazırlıkta şarttır (D50).
- Gerçek telefon, Firefox, Safari ve gerçek ekran okuyucu denenmedi.
