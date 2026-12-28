# Provider dönüşünde 90 saniye sözü

Type: grilling
Status: resolved

## Question

Uzun provider kesintisinden sonra gönderim hesapla yaklaşık 88 saniyede sürer: asılı istek 10, en uzun bekleme 75, iş yoklaması ve sıra 3 saniye. Söz 90 saniye. Payı yalnızca 2 saniye olan söz, sistem doğru çalışırken ✗ verebilir. Ne yapılsın?

- **Sözü 100 saniye yapmak (öneri):** Uygulama değişmez. Bedeli: söz biraz gevşer.
- **Bağlanma sınırını 2-3 saniyeye indirmek:** Hesap yaklaşık 80 saniye olur. Yavaş ama çalışan bağlantı "gitmedi" sayılabilir.
- **En uzun beklemeyi 60 saniyeden 45 saniyeye indirmek:** Hesap yaklaşık 69 saniye olur. Uzun kesintide provider'a daha sık istek gider, D21 değişir.

Ölçüm (28 Aralık 2026, bugünkü ayarlarla): Provider'ın ağdan koptuğu 229-363 saniyelik 6 kesintide, 12 kanal ölçümünde ilk kabul en geç 73,2 saniyede geldi. Hesaplanan 88 saniye çürütülmedi: denemeler çoğunlukla 4 saniye sürdü, 10 saniyelik asılma yalnızca kesintinin başında görüldü.

İkinci ve üçüncü seçenek denenmedi. Hesabın kanıtı: [Öldürülen servise asılı kalan bağlantılar](18-asili-baglantilar.md).

## Answer

Kullanıcı 29 Aralık 2026'da onayladı: söz **100 saniyedir**, uygulama değişmez. 503, 500, 401, ulaşılamama ve anlaşılmayan ret için aynıdır; süre kesinti bitince başlar.

- **Neden:** Hesaplanan en kötü durum yaklaşık 88 saniyedir; 90 saniye, sistem doğru çalışırken ✗ verebilirdi. Ölçülen en uzun süre 73,2 saniyedir.
- **Elenen:** Bağlanma sınırını indirmek, yavaş ama çalışan bağlantıyı kesebilir. En uzun beklemeyi 45 saniyeye indirmek provider'a daha sık yük bindirir.
