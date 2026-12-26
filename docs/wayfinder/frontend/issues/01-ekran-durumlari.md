# Ekranların durumları ve akışı

Type: grilling
Status: resolved

## Question

`/` ve `/campaigns/$id` hangi durumları gösterir, pazarlamacı birinden diğerine nasıl geçer?

- Kampanya durumlarının (`generating`, `ready`, `queued`, `sending`, `completed`, `rejected`, `failed`) ekrandaki karşılığı.
- Desteklenmeyen koşul onayı, 0 kişilik kitle ve kapalı adres anahtarının akıştaki yeri.
- Bir kart üretilirken diğer kartlarda ne yapılabildiği: kampanyada aynı anda tek üretim çalışır (D40).
- Başlatma onay penceresinin içeriği: başlatma geri alınamaz.
- 409, bağlantı kopması ve dolan AI bütçesi.

## Answer

Ana kurallar D48'de, API ve durum değişiklikleri `docs/spec.md` içindedir. Ekranın istediği veri: [frontend.md](../../../design/frontend.md).

### Kampanya durumunun ekrandaki karşılığı

| Durum | Geçmiş listesinde | `/campaigns/$id` |
|---|---|---|
| `generating` | Hazırlanıyor | Hazırlık. Kitle, SMS ve email kartları baştan görünür, sırayla dolar |
| `ready` | Taslak | Hazırlık. Metinler yazılıyor, eksik veya hatalı olabilir |
| `queued` | Alıcılar hazırlanıyor | Takip. Durdur kapalıdır: "Gönderim başlayınca durdurabilirsin" |
| `sending` | Gönderiliyor; bir kanal bile durdurulmuşsa **Karar bekliyor** ve listenin başında | Takip |
| `completed` | Tamamlandı | Takip, sonuç özeti olarak kalır. Geç gelen sonuçlar sayıları günceller |
| `rejected` | Reddedildi | Neden, yazılan istek ve **İsteği düzenle** |
| `failed` (kural) | Başarısız | Neden ve **Tekrar dene**, aynı kampanyada |
| `failed` (alıcı hazırlama) | Başarısız | "Hiç mesaj gitmedi" ve **Bu istekle yeni kampanya** |

**İsteği düzenle** ve **Bu istekle yeni kampanya**, `/` sayfasını istek dolu halde açar. Yeni kampanya oluşur, eskisi geçmişte kalır.

### İstekten metne

- Sunucu kampanyayı kaydedince `/campaigns/$id` açılır, AI beklenmez. Kaydedilemezse `/` sayfasında kalınır, metin silinmez ve tekrar aynı key ile gider.
- Desteklenmeyen koşul kitle kartının içinde, kural ve sayıyla birlikte görünür: **Bu koşul olmadan devam et** veya talimat. Onaya kadar metin kartları "Kitle onayını bekliyor" der. Metinler zaten varsa korunur, yalnızca başlatma kapanır.
- Kapalı adres sayısı, nedenleri ve anahtarı kitle kartında sayının altındadır.
- 0 kişilik kanal için metin üretilmez. Kart **SMS'i kapat** düğmesi gösterir, başlatma o ana kadar kapalıdır.
- Metin eksikse kart "Metin henüz yok" ve **Metni üret** gösterir. Anahtarlar AI çağrısı başlatmaz.

### Üretim sürerken

- Arayüz üretimin bitmesini bekler. Diğer kartlara yazılabilir; Kaydet, Talimatı gönder, anahtarlar, koşul onayı ve Başlat kapalıdır ve nedeni yazar. Üretilen kart salt okunurdur.
- İşlem sıraya alınmaz. Bu seçenek konuşuldu ve bırakıldı.
- Elle düzenleme Kaydet ve Vazgeç ile yapılır. Kaydedilmemiş değişiklik varken Başlat ve o kartın talimatı kapalıdır.

### 409

- `generation_in_progress` (üretim başka sekmede başladı): ekran bekleme haline geçer, yazılan metin kalır.
- Eski `version`, başka alan değişmiş: kayıt güncel `version` ile bir kez otomatik tekrarlanır.
- Eski `version`, aynı metin değişmiş: iki metin görünür, **Benimkini kaydet** veya **Yenisini al** seçilir.
- Başlatma: otomatik tekrarlanmaz. Pencere kapanır, güncel hal görünür, onay yeniden istenir.
- Bir sekmedeki değişiklik diğerinde kendiliğinden görünür. Yolu canlı veri ticket'ında seçilir.

### Onay pencereleri

- **Başlat** (D50 ile değişti: son metinler ve uyarılar Kontrol adımına taşındı, pencere kısaldı): Kanal başına kişi sayısı, ret metni dahil son metinler ve varsa uyarılar: herkese gönderim, kapalı adresler dahil, onaylanan desteklenmeyen koşullar, değişen indirim yüzdesi. "Metin ve kural değişmez. Bu arada izni kapanan kişiye mesaj gitmez. Gönderimi durdurabilirsin, giden mesaj geri alınamaz." Düğmede sayı yazar: **3.000 SMS ve 5.000 email gönder**.
- **Durdur:** Tek cümle, çünkü pencere açıkken gönderim sürer.
- **Devam et:** Devam etmenin sonucu yazar.
- **Bitir:** "Kalan 1.240 kişiye SMS gönderilmeyecek."
- Durdur, Devam et ve Bitir kanal başınadır; "hepsini durdur" yoktur.

### Bağlantı ve AI limiti

- Bağlantı kopunca son veriler ekranda kalır. Ekran önce yeniden bağlanıp AI metnini kaldığı yerden okur, olmazsa son durumu API'den alır. Gönderim sayılarının her zaman en günceli gelir. Birkaç saniye sonra son güncelleme saatiyle bir şerit çıkar; Durdur açık kalır.
- Başlatma yanıtı gelmezse "başarısız" denmez, kampanyanın gerçek durumu sorulur.
- Günlük AI tavanı backend'de kalır, ayrı ekranı yoktur. Dolunca normal üretim hatası gibi tek satır nedenle görünür.
