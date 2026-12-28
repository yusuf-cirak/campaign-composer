# Uzun beklemelerin kısaltılması

Type: grilling
Status: resolved

## Question

1, 5, 15 dakikalık tekrarlar, 1 saatlik belirsizlik, 24 saatlik son süre, 1 ve 72 saatlik webhook bekleme süreleri bir koşuda nasıl kısalır?

- Bugün yalnızca `SCC_RETRY_WAITS` ayarlanıyor ve bütün worker'lar için ortak. Kısaltma koşuya mı, kampanyaya mı, bütün sisteme mi ait olur?
- Üretim kodunda test dalı oluşturmadan bu değer karar veren koda nasıl ulaşır? `domain` fonksiyonları süreleri bugün nereden alıyor?
- Normal kampanyanın süreleri yanlışlıkla kısalamaz. Bunu ne garanti eder?
- Kontrol işinin dakikada bir çalışması, en kısa anlamlı süreyi nasıl sınırlar?
- Her sürenin koşudaki değeri ne olur? Ekran gerçek süreyi nereden bilir?

## Answer

Kullanıcı 28 Aralık 2026'da onayladı.

1. **Telefon kapalı tekrarı** kısaltılmaz: uygulamanın kendisi artık 5, 10 ve 20 saniye bekler (D21, [30](../../../issues/30-bekleme-ve-devre-kesici.md)).
2. **Kısalan tek bekleme** provider'a ilk sorudur: SMS'te 5, email'de 15 dakika yerine 20 saniye. Soru işi dakikada bir çalıştığı için fiilen 20-80 saniye sürer.
3. **Yolu:** Süre ayarı değişmez. Sistem gerçek saati kendi koduyla yazar; yönetici bunu kanıt olarak kaydeder, sonra yalnızca kendi kampanyasının `provider_sent` satırlarında `next_check_at` değerini öne çeker. Üretim koduna test ayarı girmez, diğer kampanyalar etkilenmez, yönetici ölürse gerçek süreler geçerli kalır. Yöneticinin uygulama tablolarına yazabildiği ikinci şey budur; ilki izin kapatmaydı.
4. **Koşuya girmeyenler:** 1 saatlik belirsizlik, 72 saatlik email bekleyişi ve 24 saatlik son süre. Seçilen arızalar bunlara dayanmaz, bugünkü testler saati geri alarak dener.
5. **Kısalmayanlar:** 503, 429, 401 ve devre kesici beklemeleri, worker kurtarma süresi, belirsiz mesaja 10 saniyede bir soru. Süre sözleri bunları ölçer. Beklenen süre aralık olarak denetlenir, çünkü %25'e kadar sapma eklenir.
6. Öne çekme her koşuda açıktır.
7. **Ekran** "Sistem 5 dakika bekleyecekti, koşuda 20 saniyeye indirildi" yazar. Gerçek süre Postgres'teki saatten hesaplanır; kurala uymayan süre ✗ olur.
