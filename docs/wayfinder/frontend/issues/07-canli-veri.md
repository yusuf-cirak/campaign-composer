# Canlı veri yaklaşımı

Type: grilling
Status: resolved
Blocked by: 04

## Question

Ekran SSE verisini nasıl alır, nerede tutar ve bağlantı kopunca ne gösterir?

- Gönderim sayıları ve taslak metni için tek kaynak: Query cache'i veya ayrı state.
- Kopma, yeniden bağlanma, AI'ın yeniden çağrılmasıyla silinen taslak ve kaçırılan bitiş.
- Birden çok sekmede bağlantı sınırı.
- Akan metnin ekran okuyucuyu her parçada kesmemesi.

Araştırmanın ortaya çıkardığı sorular:

- Sayfa üretim sırasında yenilenince `Last-Event-ID` gitmez. Taslağın baş kısmı nereden gelir?
- Yeniden bağlanırken gelen 502 akışı kalıcı kapatır. Yeni bağlantıyı kim, hangi aralıkla açar?
- Altıncı sekme bütün istekleri kilitler. Bu nasıl önlenir?

"Ekranların durumları ve akışı" ticket'ından gelenler:

- Kesin sıra: önce yeniden bağlan ve AI metnini kaldığı yerden oku, olmazsa son durumu API'den al. Kaç denemeden sonra API'ye geçilir?
- Bir sekmedeki değişiklik diğerinde kendiliğinden görünmelidir. Bunu `BroadcastChannel` mı, SSE akışı mı taşır?

## Answer

Kurallar D52'de, elenen seçenekler [ADR 0025](../../../adr/0025-canli-veri.md) içinde, SSE olayları spec §8'dedir.

- **Taslağın başı:** Kaldığı yer bilinmiyorsa sunucu tam durumu ve taslağın tamamını yollar.
- **502 sonrası:** Yeni bağlantıyı ekranın kodu açar: 1, 2, 4, 8, en fazla 15 saniye. Üç başarısız denemeden sonra durum API'den de alınır.
- **Altıncı sekme:** Gizli sekme bağlantısını 10 saniye sonra kapatır.
- **Sekmeler arası:** Değişikliği canlı bağlantı taşır, `BroadcastChannel` kullanılmaz.
- **Tek kaynak:** Durum ve sayılar Query cache'inde, akan taslak ekranın kendi state'inde.

Denenmedi: Firefox, Safari, gerçek nginx arkası ve seçilen süreler. Kalıcı prototipte ve ticket 05 ile 14'ün kabul kriterlerinde sınanır.
