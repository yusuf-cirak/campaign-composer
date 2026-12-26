# Canlı veri yaklaşımı

Type: grilling
Status: open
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
