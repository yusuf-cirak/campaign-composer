# Hazırlık adımları ve başlatma

Type: task
Status: open
Blocked by: 10

## Question

Kitle, Mesajlar ve Kontrol adımları; elle düzeltme, düzenleme isteme ve başlatma onayı.

**Kaynak:** D8, D30, D36, D45, D48, D50; [ekran durumları](01-ekran-durumlari.md); [seçilen taslak](05-hazirlik-taslaklari.md)

## Kabul kriterleri

- [ ] 1280×690 ve üstünde sayfa kaymaz; küçük pencere ve telefonda yatay taşma olmaz
- [ ] İleri gidilemiyorsa nedeni düğmenin yanında yazar
- [ ] Talimat alanı **Düzenleme iste** ile açılır; kapatınca ve 422 alınca yazılan metin kalır
- [ ] Yazılmakta olan metin, canlı güncelleme geldiğinde silinmez
- [ ] Eski `version`: başka alan değiştiyse kayıt bir kez tekrarlanır; aynı metin değiştiyse iki metin görünür ve pazarlamacı seçer
- [ ] Üretim sürerken kapalı olan işlemler nedenini yazar ve sıraya alınmaz
- [ ] Kapalı adres anahtarı ve kanal anahtarı AI çağırmaz; eksik metin **Metni üret** gösterir
- [ ] SMS sınırı ret metni dahil sayılır, email önizlemesi son hali gösterir, metne yazılan HTML çalışmaz
- [ ] Kontrol adımı herkese gönderim, kapalı adres, desteklenmeyen koşul ve değişen indirim uyarılarını gösterir
- [ ] **Kontrole geç** düğmesine çift tıklamak gönderimi başlatmaz; onay penceresinde odak **Vazgeç**'tedir
- [ ] Başlatma yanıtı gelmezse kampanyanın gerçek durumu sorulur, istek kendiliğinden tekrarlanmaz
