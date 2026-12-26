# Ana sayfa ve canlı yazım

Type: task
Status: open
Blocked by: 09

## Question

Pazarlamacı isteğini yazar veya örnek seçer, kampanya sayfası açılır ve kitle, SMS, email sırayla ekrana yazılır.

**Kaynak:** D37, D46, D48, D50, D52; [ekran durumları](01-ekran-durumlari.md); [seçilen taslak](05-hazirlik-taslaklari.md)

## Kabul kriterleri

- [ ] Örnek istek kutuyu doldurur, göndermez; test modunda örnek dışı metin kutuda kalır ve açıklama görünür
- [ ] Çift tıklama ve bağlantı hatası sonrası tekrar aynı `Idempotency-Key` ile gider
- [ ] Geçmişte istek, tarih, kanallar ve durum görünür; "Karar bekliyor" başta durur; boş liste ve 100 kampanya düzeni bozmaz
- [ ] Yazılan son karakter 1366, 1280, 768 ve 360 px genişlikte görünür kalır; pazarlamacı kaydırınca izleme durur
- [ ] Sayfa yenilenince yazılmış metin hemen görünür, harf harf tekrar oynatılmaz
- [ ] Yazım yarıda kalınca eski metin silinir ve "Yazım yarıda kaldı, baştan yazılıyor" yazar
- [ ] Desteklenmeyen koşul canlı ekranda onaylanabilir; onaya kadar metin kartları bekler
- [ ] Reddedilen istek ve kural hatası nedenini ve sonraki adımı gösterir
- [ ] Ekran okuyucuya yalnızca dönüm noktaları duyurulur
