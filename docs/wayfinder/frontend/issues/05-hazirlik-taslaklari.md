# Hazırlık görünümünün taslakları

Type: prototype
Status: resolved
Blocked by: 01, 02

## Question

Kitle, SMS, email ve talimat kutuları aynı ekranda nasıl yerleşmeli?

Birbirinden gerçekten farklı 2-3 atılabilir taslak hazırlanır ve kullanıcı seçer. Her taslak akan metni, uzunluk hatasını, desteklenmeyen koşulu, kapalı adresleri ve başarısız üretimi göstermelidir.

## Answer

Kural D50'de, elenen yerleşimler [ADR 0023](../../../adr/0023-hazirlik-yerlesimi.md) içindedir. Seçilen taslak (yalnızca kullanıcı açabilir): https://claude.ai/artifact/DWNYxjddKg6VxA4eaAWh1S, **Adım**.

- **`/`:** Üstte istek kutusu, kısa başlıklı örnekler ve **Kampanyayı hazırla**; altında geçmiş kampanyalar.
- **Canlı yazım:** Kitle, SMS ve email yan yana, sırayla dolar. Bitince ekran değişmez, **Kitleyi kontrol et** adımlara götürür. Desteklenmeyen koşulun onayı burada da istenir.
- **Adımlar:** Kitle, Mesajlar, Kontrol. Her adımın altında durumu yazar.
- **Kart:** Metnin altında **Düzenleme iste** ve **Elle düzelt**. Talimat alanı basınca açılır.
- **Kitle çubuğu:** SMS soldan, email sağdan başlar; ikisini de alacak kişiler çubukta ve yazıyla görünür.
- **Onay penceresi:** Odak **Vazgeç** düğmesindedir.
- **Sayfa kaymaz:** Taslakta ölçülen alt sınır, 48 px'lik taslak şeridi dahil 1280×690'dır.

Taslakta denenmeyenler: 409 çakışması, talimatın başarısız olması, herkese gönderim uyarısı, reddedilen istek ve bağlantı kopması. Kalıcı prototipte ele alınır.

## Comments

Taslaklar (yalnızca kullanıcı açabilir): https://claude.ai/artifact/DWNYxjddKg6VxA4eaAWh1S.

- **A, Masa:** Kitle üstte tam genişlikte, SMS ve email altında yan yana. Başlat ve nedeni hep görünen alt çubuktadır.
- **B, Odak:** Solda bölüm listesi ve durumları, sağda yalnızca seçilen bölüm.
- **C, Belge:** Kitle, SMS, email ve başlatma tek sütunda sırayla okunur. Talimat kutuları kenar boşluğundadır.

Kullanıcı A'yı beğendi, ama kaydırma gerektirmeyen, birden fazla adımlı bir form istedi. Aynı bağlantıya dördüncü taslak eklendi ve seçildi (D50):

- **Adım:** 1 Kitle, 2 Mesajlar (SMS ve email yan yana), 3 Kontrol. Her adımın durumu üstte hep görünür. Sayfa 1280×690 ve üstünde kaymaz, uzun email kendi kutusunda kayar.

Seçimle birlikte istek ekranı ve metinlerin canlı yazılması istendi. İkisi de taslağa eklendi; metinler sırayla akar. Ardından kartlar AI sohbetlerindeki gibi değişti: talimat kutusu **Düzenleme iste** ile açılır, yanında **Elle düzelt** vardır.
