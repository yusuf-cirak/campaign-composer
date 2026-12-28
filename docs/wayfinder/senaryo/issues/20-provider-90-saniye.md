# Provider dönüşünde 90 saniye sözü

Type: grilling
Status: open

## Question

Uzun provider kesintisinden sonra gönderim hesapla yaklaşık 88 saniyede sürer: asılı istek 10, en uzun bekleme 75, iş yoklaması ve sıra 3 saniye. Söz 90 saniye. Payı yalnızca 2 saniye olan söz, sistem doğru çalışırken ✗ verebilir. Ne yapılsın?

- **Sözü 100 saniye yapmak (öneri):** Uygulama değişmez. Bedeli: söz biraz gevşer.
- **Bağlanma sınırını 2-3 saniyeye indirmek:** Hesap yaklaşık 80 saniye olur. Yavaş ama çalışan bağlantı "gitmedi" sayılabilir.
- **En uzun beklemeyi 60 saniyeden 45 saniyeye indirmek:** Hesap yaklaşık 69 saniye olur. Uzun kesintide provider'a daha sık istek gider, D21 değişir.

Hiçbiri 5 dakikalık kesintide denenmedi. Kanıt: [Öldürülen servise asılı kalan bağlantılar](18-asili-baglantilar.md).
