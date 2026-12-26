# Hazırlık adımları ve başlatma

Type: task
Status: resolved
Blocked by: 10

## Question

Kitle, Mesajlar ve Kontrol adımları; elle düzeltme, düzenleme isteme ve başlatma onayı.

**Kaynak:** D8, D30, D36, D45, D48, D50; [ekran durumları](01-ekran-durumlari.md); [seçilen taslak](05-hazirlik-taslaklari.md)

## Kabul kriterleri

- [x] 1280×690 ve üstünde sayfa kaymaz; küçük pencere ve telefonda yatay taşma olmaz
- [x] İleri gidilemiyorsa nedeni düğmenin yanında yazar
- [x] Talimat alanı **Düzenleme iste** ile açılır; kapatınca ve 422 alınca yazılan metin kalır
- [x] Yazılmakta olan metin, canlı güncelleme geldiğinde silinmez
- [x] Eski `version`: başka alan değiştiyse kayıt bir kez tekrarlanır; aynı metin değiştiyse iki metin görünür ve pazarlamacı seçer
- [x] Üretim sürerken kapalı olan işlemler nedenini yazar ve sıraya alınmaz
- [x] Kapalı adres anahtarı ve kanal anahtarı AI çağırmaz; eksik metin **Metni üret** gösterir
- [x] SMS sınırı ret metni dahil sayılır, email önizlemesi son hali gösterir, metne yazılan HTML çalışmaz
- [x] Kontrol adımı herkese gönderim, kapalı adres, desteklenmeyen koşul ve değişen indirim uyarılarını gösterir
- [x] **Kontrole geç** düğmesine çift tıklamak gönderimi başlatmaz; onay penceresinde odak **Vazgeç**'tedir
- [x] Başlatma yanıtı gelmezse kampanyanın gerçek durumu sorulur, istek kendiliğinden tekrarlanmaz

## Answer

Ekranlar `web/src/components/campaign/`, başlatma engelleri ve uyarıları `web/src/lib/preparation.ts` içindedir.

- **Test:** Kriterler `web/src/steps.test.tsx` içindedir. 122 test container'daki Chromium'da geçti; üç adım beş pencere boyutunda ölçülür.
- **Yazılan metin adımların üstünde durur.** Adım değiştirmek, talimat alanını kapatmak veya canlı güncelleme onu silmez. Sayfa yenilenirse kaybolur.
- **Aynı metin değişince** iki hali, kaydetmeye basmadan, değişiklik canlı bağlantıdan geldiği anda görünür. Yoksa kayıt güncel `version` ile gider ve diğer değişikliği sessizce ezerdi.
- **Onay penceresi açıldığı andaki `version`'a bağlıdır.** Pencere açıkken kampanya değişirse kapanır ve onay yeniden istenir.
- **Neden kodları** spec §8'e yazıldı.
- **Sahte API** artık `version` kontrol eder, metin, kanal ve kitle değişikliklerini uygular. Altı yeni senaryo eklendi.

Sınırlar:

- Taslaktaki SMS/Email sekmesi telefonda yoktur; kartlar alt alta durur, böylece hatalı kart gizli kalmaz.
- Başlatılan kampanya şimdilik yalnızca durum adını gösterir. Takip ekranı 12 numaralı ticket'tadır.
- Gerçek telefon, Firefox, Safari ve gerçek ekran okuyucu denenmedi.
