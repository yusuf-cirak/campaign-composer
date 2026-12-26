# Canlı takip ekranı

Type: task
Status: open
Blocked by: 09

## Question

Gönderimin sayıları, nedenleri ve durdurma kararları.

**Kaynak:** D43, D44, D49, D51, D52; spec §7; [seçilen taslak](06-takip-taslaklari.md)

## Kabul kriterleri

- [ ] Bütün takip senaryoları 1366, 768 ve 360 px genişlikte okunur, yatay taşma olmaz
- [ ] Durum sayılarının toplamı her güncellemede hedefe eşittir; değilse test kırılır
- [ ] Durumlar renkler kapalıyken ayrılır
- [ ] Telefonda durdurulan kanal kaydırmadan görünür; kanal satırına dokununca karar düğmeleri görünür olur
- [ ] **Durdur**, **Devam et** ve **Bitir** onay ister; istek sürerken ikinci kez gönderilmez; 409'da güncel durum görünür
- [ ] **Bitir** penceresindeki kişi sayısı pencere açıkken de güncel kalır
- [ ] Karar süresi ve 429 geri sayımı sunucunun verdiği bitiş anından hesaplanır; gizli sekmeden dönünce doğrudur
- [ ] Bağlantı kopunca sayılar saatiyle kalır ve gönderimin sürdüğü yazılır
- [ ] Tek kanallı kampanyada kanal satırı ve boş ikinci kart görünmez
