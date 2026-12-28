# Sözlerin denetlenmesi ve kanıt

Type: grilling
Status: resolved
Blocked by: 03, 06

## Question

✓ veya ✗ kararını ne verir ve kanıtı nedir?

- **Bağımsız tanık:** Mock provider'ın aldığı mesajlar bellektedir ve kendisi ölünce silinir. O koşuda tanık kim olur?
- **Eşleştirme:** `deliveries`, `campaign_stats` ve provider'ın listesi kişi kişi nasıl karşılaştırılır?
- **Çift mesaj:** D22'nin izin verdiği tekrar ile hata olan tekrar nasıl ayrılır?
- **Bitiş:** Koşu ne zaman biter, hangi süre aşılırsa ✗ olur? Hiç bitmeyen koşu nasıl kapanır?
- **Kanıtsız koşu:** Arıza hiç etki etmediyse (kampanya önce bittiyse) sonuç ✓ veya ✗ değildir. Üçüncü sonucun adı ne olur?
- **Rastgelelik:** İzin değiştirici kesin sayıyı bozar. Koşuda kapatılır mı, yoksa sözler onu hesaba mı katar?
- Denetimin kendisinin yanlış ✓ vermediği nasıl kanıtlanır?

Önceki kararların yanıtladıkları:

- **Tanık:** Provider kesintide ölmez, kayıtlarını korur. Kanıtsız koşunun adı "denenmedi"dir ("Senaryo listesi ve sözleri").
- **Kanıt** koşu dosyasına yazılır: kişisel veri yok, söz başına en fazla 20 örnek ve toplam sayı ("Koşunun kaydı ve olay akışı").

"Provider arızalarının birleştirilmesi" kararından gelenler:

- Koşu sırasında rastgele hata yoktur; beklenen sonuç yalnızca plandan hesaplanır.
- Provider'ın açılış kimliği değişirse koşu durur, kanıtı kaybolan sözler "denenmedi" olur.

## Answer

Kullanıcı 28 Aralık 2026'da onayladı.

1. **Tanık ve eşleştirme:** Tanık provider'ın kaydıdır. Yalnızca toplamlar karşılaştırılsaydı, birine iki mesaj gidip öbürüne hiç gitmemesi görünmezdi. Koşu sonunda üç karşılaştırma yapılır:
   - **Kişi kişi:** Provider'ın son durumu ile `deliveries` satırı `delivery_id` üzerinden eşleşir. `failed` nedeni provider'ın hata koduna uymalıdır.
   - **Sayaçlar:** `campaign_stats`, `deliveries` satırlarının sayımına eşittir.
   - **Ekran:** `api`'nin döndürdüğü sayılar `campaign_stats` ile aynıdır.

   Provider'a yalnızca koşunun kampanyasını veren yeni bir `/admin` adresi eklenir. Telefon, email ve metin yerine adresin özetini (hash) verir.
2. **Çift mesaj:** Aynı adres ve kanalda ikinci kabul, yalnızca önceki mesaj "telefona ulaşılamadı" ile sonuçlandıktan sonra geçerlidir. Diğer her ikinci kabul, teslim edilmese bile ✗ olur.
   - D22'nin tekrarı için istisna gerekmez: mesaj provider'da gerçekten yoksa yeniden gönderilince yine tek kayıt oluşur.
   - Tek istisna "çok geç işleme" arızasıdır: bilinen sınır, en fazla 3 mesaj.
3. **İzin değiştirici açık kalır.** Sözler kesin atlanan sayısı istemez. Kapatmak worker'a yeni bir ayar yolu gerektirir ve sistemi gerçeğinden uzaklaştırırdı. `customer_consents` yalnızca son değeri tuttuğu için yönetici değişen izinleri saniyede bir okuyup geçmişini saklar. Okuma 2 dakikadan uzun kesilirse izin sözü "denenmedi" olur, çünkü değiştirici izni 2 dakikada geri alır.
4. **İzin sözünün hükmü:** Sınır, `batch_id` (UUIDv7) içindeki saattir; bu kimlik son kontrolden önce üretilir.
   - İzin bu saatten önce kapandıysa ve hâlâ kapalıyken mesaj kabul edildiyse ✗.
   - İzin bu saat ile provider'ın kabulü arasında kapandıysa hüküm verilmez; sayısı kanıtta "ayırt edilemeyen" diye yazar.
   - STOP ve spam sözünde koşu sonundaki değere bakılmaz, çünkü izin değiştirici o izni de rastgele açabilir (koddan okundu). İznin sonuçtan sonra kapandığı geçmişte görünmelidir.
5. **Bitiş anı:** Sabit süre değil sessizlik beklenir: bütün gönderimler son durumda, provider'da bekleyen istek ve yollanacak webhook yok, `webhook_events` içinde işlenmemiş olay yok. Kanıt bundan sonra bir kez okunur.
6. **Süre sınırı:** Son arıza bittikten 8 dakika sonra; arıza yakalanamadıysa vazgeçildiği andan sayılır. Hesap: kurtarma 2,5, kalan gönderim 1, tekrarlar 1, provider'a sorular 1,5 ve 2 dakika pay. Ölçülmedi, ilk koşularda ölçülür. Sınır dolunca sırasıyla:
   1. Kanıt okunur, eksik sözler ✗ olur.
   2. Provider planı silinir, kapalı servisler açılır.
   3. Kampanya iptal edilir; yoksa süren kampanya sonraki koşuyu engellerdi.
7. **Süre sözlerinin ölçümü:** "Sürdü" anı, provider'ın o kanalda başlangıç anından sonra kabul ettiği ilk mesajın saatidir. Başka kampanyanın mesajı da sayılır, çünkü söz kanal içindir. Kanalda gönderilecek kimse kalmadıysa söz "denenmedi" olur.
8. **Sonucun önceliği:** Kanıtlanmış ihlal her zaman ✗ olur, arıza etki etmemiş olsa bile. ✓ için hem arızanın etkisi hem kanıtın tamamı gerekir; boş veya eksik kanıt "denenmedi" verir. Koşunun genel sonucu en kötü sözün sonucudur: ✗, "denenmedi", "bilinen sınır", ✓.
9. **Denetimin denetimi:**
   - Hüküm, kanıtı alıp sonuç dönen saf bir fonksiyondur. Her söz için sağlam kanıt tek yerinden bozulur ve yalnızca ilgili sözün ✗ olması beklenir. Bozma testi olmayan söz eklenmez.
   - Uygulamadan son izin kontrolü ve provider'a sorma adımı birer kez elle kaldırılır, gerçek koşunun ✗ verdiği görülür. Sonucu uygulama ticket'ına yazılır, kalıcı test olmaz.
