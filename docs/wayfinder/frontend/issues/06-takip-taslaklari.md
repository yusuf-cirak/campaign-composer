# Canlı takip görünümünün taslakları

Type: prototype
Status: resolved
Blocked by: 05

## Question

İki kanalın sekiz farklı sayısı, nedenleri ve kararları ilk bakışta anlaşılacak şekilde nasıl gösterilmeli?

2-3 atılabilir taslak hazırlanır ve kullanıcı seçer. Her taslak masaüstünde ve telefonda şunları göstermelidir: süren gönderim, 429 beklemesi, sistemin durdurduğu kanal ve kalan karar süresi, tamamlanmış ama sonuç bekleyen kampanya, doğrulanamayanlar.

## Answer

Kural D51'de, elenen yerleşimler [ADR 0024](../../../adr/0024-takip-yerlesimi.md) içindedir. Seçilen taslak (yalnızca kullanıcı açabilir): https://claude.ai/artifact/AQGG2a9Z5Pzn7Jh3ASUyjX, **Hatlar**.

- **Telefon:** Üstteki yapışkan kanal satırı iki kanalın durumunu hep gösterir ve kartına indirir. 360 ve 320 px genişlikte denendi.
- **429 beklemesi:** Kartta kalan saniye ve "kendiliğinden sürer, kimse atlanmaz" yazar.
- **Tamamlanmış, sonuç bekleyen:** Başlığın altında kanal başına bekleyen sayısı ve en geç ne zaman biteceği yazar.
- **Doğrulanamadı:** "Ulaşmış olabilir. Çift mesaj gitmesin diye yeniden gönderilmez."
- **Canlı güncelleme:** Klavye odağını bozmaz.

Taslakta olmayanlar: 401/403 ile duran kanal, 503 beklemesi, tek kanallı kampanya ve alıcı hazırlama hatası. Kalıcı prototipte ele alınır. Gerçek telefon ve ekran okuyucuyla denenmedi.

## Comments

Üç atılabilir taslak hazır: **Hatlar** (kanal başına kart), **Tablo** (satırda durum, sütunda kanal), **Sonuçlar** (sonuca göre üç grup).
