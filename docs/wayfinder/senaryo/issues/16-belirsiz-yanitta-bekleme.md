# Art arda gelen belirsiz yanıtta kanalın beklemesi

Type: grilling
Status: open

## Question

Provider üst üste 500, 502, 504 döner veya yanıt vermezse kanal ne zaman ve ne kadar bekler?

- **Tespit (koddan okundu, ölçülmedi):** `domain/turn.go` içindeki `CloseTurn`, belirsiz yanıtta (`Unanswered`) kanalı duraklatmaz. Her tur yeni kişileri harcar; üçüncü denemesi de bulunamayan kişi `failed` olur. Birkaç dakikalık 500 kesintisi, sağlam kişilerin çoğunu `failed` yapabilir. 503'te bu olmaz.
- **Önce ölçüm:** Sorun gerçek Postgres ve mock provider ile, kesinti süresine göre `failed` sayısı ölçülerek gösterilir.
- **Kabul edilen yön:** Tek belirsiz yanıtta kanal durmaz. Art arda gelirse 503'teki gibi uzayan aralıklarla bekler.
- Kaçıncı yanıtta başlar? Kanal beklerken belirsiz kişiler provider'a sorulmaya devam eder mi?
- Kesintide kaç kişinin `failed` olması kabul edilir? Senaryonun sözü bu sayıya göre yazılır.
- **Çift gönderim:** Kullanıcı sistemde çift gönderim sorunu olmasını istemiyor. Bugün kişi, yalnızca iki sorguda da bulunamayınca yeniden gönderilir; provider isteği bundan da sonra işlerse iki mesaj gider. Sorular daha uzun süreye yayılırsa bu ihtimal ne kadar azalır, bekleyen kişiye maliyeti ne olur? Diğer seçenek hiç yeniden göndermemektir; o zaman gerçekten gitmeyen mesaj kaybolur.
- D21 ve D22 nasıl değişir?

Kararlaşan kısım (28 Aralık 2026, [30](../../../issues/30-bekleme-ve-devre-kesici.md)):

- Kanal üst üste üçüncü belirsiz yanıtta durur: 10, 20, 40, en fazla 60 saniye. Kullanıcı devre kesiciyi ve 10 saniyeyi seçti; eşik 3 uygulamada seçildi.
- Kanal dururken belirsiz mesajlar sorulmaya devam eder.
- D22 aynen kalır: iki sorguda bulunamayan mesaj yeniden gönderilir.

Kalan: birkaç dakikalık 500 kesintisinde kaç kişinin `failed` olduğunu ölçmek ve senaryonun sözünü bu sayıya göre yazmak.
