# Belirsiz sonuçta son sözü provider söyler

Retry davranışı hata türüne göre değişir: sorun kişideyse kişinin hakkı azalır, kanaldaysa kimsenin hakkı yanmaz. Mesajın gidip gitmediği bilinmiyorsa sırayla Postgres'e, Valkey'deki kabul kaydına ve provider'a bakılır.

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D21, D22, D44, D45.

## Hata sınıflarında elenen seçenekler

- 503'te kişinin deneme hakkını düşürmek (önceki tasarım): uzun kesintide numarası sağlam kişiler `failed` olurdu.
- Kişi hatasını 1, 5 ve 15 dakika sonra denemek (önceki karar): kampanya 21 dakika sürerdi. 28 Aralık 2026'da kullanıcı 5, 10 ve 20 saniyeyi seçti. Bedeli: yarım dakikadan uzun kapalı kalan telefon mesajı almaz; `SCC_RETRY_WAITS` ile uzatılabilir.
- Sapmayı kişi başına çekmek: birlikte hata alan 100 kişi farklı anlara dağılır, tek istek yerine birçok küçük istek gider.
- Sapmayla beklemeyi kısaltabilmek (full jitter): provider'ın istediği süreden önce istek gidebilirdi.
- İlk belirsiz yanıtta kanalı durdurmak: tek kopan bağlantı bütün kampanyaları bekletirdi.
- Belirsiz yanıtta hiç durmamak (önceki karar): 500 kesintisi sürerken her tur yeni kişilerin tekrar hakkını harcardı.
- Devre kesici için kütüphane: durum worker belleğinde kalırdı. Postgres'teki kanal durumu bütün worker'larda ortaktır ve yeniden başlatmada kaybolmaz.
- Tümü 400 alan batch'i ikiye bölerek hatalıyı aramak (önceki tasarım): yaklaşık 14 istek ve kanalda yaklaşık 15 saniye demektir. Twilio hatada kişinin sırasını döndüğü için gerekmez.
- Telefonu kapalı kişiyi hiç tekrar denememek: kampanya saniyeler içinde biter, ama ikinci denemede ulaşılacak kişiler mesajı hiç almaz.
- Kampanyayı veritabanında tekrarlar bitmeden `completed` yapmak: gönderim turu ve iptal yalnızca `sending` kanala bakar, tekrarlar hiç gitmezdi. Bunun yerine ekran ana gönderimin bittiğini yazar.
- Geciken email'i bizim tekrar etmemiz: Twilio zaten dener, aynı email iki kez gidebilir.
- Mesaja süre sınırı koymamak (önceki tasarım): kesinti hakkı yakmadığı için sınır olmazsa mesaj günler sonra gidebilir.

## İptal ve adres kapatmada elenen seçenekler

- Durdur, Devam et ve Bitir (önceki tasarım): karar bekleyen kanal, 24 saatlik karar süresi, süre kaydırma ve eski isteğin yeni durdurmayı kaldırması gibi durumlar getirir. Kimsesi kalmamış durdurulmuş kanal devam ettirilince hiç kapanmazdı. Tek ve kesin iptal yeterlidir.
- Art arda 5 içerik reddinde iptal etmek: ret kişiye özel olabilir. Batch'teki herkesin aynı nedenle reddedilmesi beklenir.
- Teslim olsa da batch'in tamamı reddedilince iptal etmek: son turda tek başına kalan kişinin reddi, geri alınamayacak biçimde bütün kanalı kapatırdı.
- Sistemin hiç iptal etmemesi: metin herkes için reddediliyorsa kalan bütün istekler boşa gider.
- Süren kampanyanın metnini düzeltmek: aynı kampanyada farklı mesajlar gitmiş olur. Pazarlamacı yeni kampanya açar.
- Her kalıcı hatada adresi hemen kapatmak: 30005 kesin değildir, sağlam numara kaybedilebilir.
- Kapalı adresi tek tek elle açmak: müşteri ekranı gerekir. Kampanya anahtarı aynı ihtiyacı karşılar.

## Belirsiz sonuçta elenen seçenekler

- Cache'i tek koruma yapmak: cache silinirse gitmiş mesaj "gitmedi" görünür ve ikinci kez gider. Bu yüzden Valkey'deki kayıt yalnızca varsa kanıt sayılır.
- Kabulü yalnızca Postgres'e yazmak: Provider yanıt verip Postgres yazması başarısız olursa bilgi kaybolur.
- Kaydı kişi kimliğiyle saklamak: eski denemenin kaydı yenisinin sanılabilir. Anahtar `batch_id`'dir.
- Valkey yazmasını beklemek: Valkey yavaşlarsa gönderim de yavaşlar.
- Mock'ta aynı mesajı tekilleştirmek (önceki tasarım): Twilio dokümanlarında karşılığı bulunamadı; gerçekte olmayan bir güvenceye dayanmış olurduk.

## Kabul kaydının kapatmadığı an

İstek yoldayken, yanıt gelmeden çökülürse kabul hiçbir yere yazılmamıştır. Goroutine yazmayı bitirmeden süreç ölürse de kayıt oluşmaz. İki durumda da provider'a sorulur.
