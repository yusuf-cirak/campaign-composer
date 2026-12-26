# Ana sayfa ve canlı yazım

Type: task
Status: resolved
Blocked by: 09

## Question

Pazarlamacı isteğini yazar veya örnek seçer, kampanya sayfası açılır ve kitle, SMS, email sırayla ekrana yazılır.

**Kaynak:** D37, D46, D48, D50, D52; [ekran durumları](01-ekran-durumlari.md); [seçilen taslak](05-hazirlik-taslaklari.md)

## Kabul kriterleri

- [x] Örnek istek kutuyu doldurur, göndermez; test modunda örnek dışı metin kutuda kalır ve açıklama görünür
- [x] Çift tıklama ve bağlantı hatası sonrası tekrar aynı `Idempotency-Key` ile gider
- [x] Geçmişte istek, tarih, kanallar ve durum görünür; "Karar bekliyor" başta durur; boş liste ve 100 kampanya düzeni bozmaz
- [x] Yazılan son karakter 1366, 1280, 768 ve 360 px genişlikte görünür kalır; pazarlamacı kaydırınca izleme durur
- [x] Sayfa yenilenince yazılmış metin hemen görünür, harf harf tekrar oynatılmaz
- [x] Yazım yarıda kalınca eski metin silinir ve "Yazım yarıda kaldı, baştan yazılıyor" yazar
- [x] Desteklenmeyen koşul canlı ekranda onaylanabilir; onaya kadar metin kartları bekler
- [x] Reddedilen istek ve kural hatası nedenini ve sonraki adımı gösterir
- [x] Ekran okuyucuya yalnızca dönüm noktaları duyurulur

## Answer

Ekranlar seçilen **Adım** taslağının görünümüyle `web/src/components/home/` ve `web/src/components/campaign/` altındadır.

- **Test:** Kriterler `web/src/preparation.test.tsx` içindedir. 64 test container'daki Chromium'da geçti; son karakterin görünürlüğü dört genişlikte her karede ölçülür.
- **Aynı anahtar:** Yanıtı kaybolan istek tekrar gönderilince aynı anahtar gider. Sunucu `generation_in_progress` dönerse kampanya zaten vardır, ekran onu açar.
- **Taslak olayına `replay` eklendi** (spec §8). Bağlantı açılırken gelen eski metin onunla ayırt edilir ve harf harf oynatılmaz.
- **Metin hatasında tek "Tekrar dene" vardır,** çünkü bir tekrar eksik metinlerin hepsini yazar.
- **Sahte API** artık oluşturma, koşul onayı ve tekrar deneme isteklerinde senaryoyu sürdürür; sayfa yenilenince kaldığı yerden devam eder. Senaryo kutusu üst ortadadır.

Sınırlar:

- **Kitleyi kontrol et** düğmesi ve adımlar 11 numaralı ticket'tadır. Canlı ekran şimdilik "Metinler hazır." yazısıyla biter.
- Gerçek telefon, Firefox, Safari ve gerçek ekran okuyucu denenmedi. Duyurular, canlı bölgelerin metni okunarak sınandı.
