# Prototipin son kontrolü

Type: task
Status: claimed
Blocked by: 11, 12

## Question

Prototip bütün olarak denetlenir, `frontend.md` ve `spec.md` ile uyumu kontrol edilir. Haritanın son işidir.

**Kaynak:** `CLAUDE.md`, Frontend tablosu; D49, D53

## Kabul kriterleri

- [x] `web-design-guidelines` ve `break-ui` bulguları giderilir veya nedeni yazılır
- [x] İstekten başlatmaya ve durdurmaya kadar bütün akış yalnızca klavyeyle tamamlanır
- [x] Azaltılmış hareket açıkken hiçbir bilgi kaybolmaz
- [x] Ekranın kullandığı her alan `frontend.md` ve `spec.md` içindedir, kullanılmayan alan silinir
- [ ] Kullanıcı bütün senaryoları tarayıcıda görür ve ekranları onaylar
- [x] Denenemeyenler (gerçek telefon, Firefox, Safari, gerçek ekran okuyucu) açıkça yazılır

## Answer

Kullanıcı onayı bekleniyor; diğer kriterler kanıtlandı. Akış, azaltılmış hareket, taşma ve ayrılma testleri `web/src/flow.test.tsx` içindedir. En kötü veri `en-kotu-veri` senaryosuyla açılır.

### Giderilenler

| Bulgu | Çözüm |
|---|---|
| Düğme, metin alanı ve anahtarda klavye odağı hiç görünmüyordu: `outline-none`, Tailwind 4'te odak çerçevesini de kapatıyor | Sınıf dört bileşenden silindi, klavye testi her durakta çerçeveyi arar |
| Email düğmesinin gittiği adres hiçbir ekranda yoktu | Kesin önizlemede düğmenin altında yazar |
| Kaydedilmemiş metin, sayfadan çıkınca sessizce siliniyordu | Sayfadan çıkarken pencere, sekmeyi kapatırken tarayıcının uyarısı sorar (D48) |
| 1.250.000 gibi sayılar kitle çubuğunun üstüne taşıyordu | İlk sütun sayıya göre genişler, iki çubuk hizalı kalır |
| Uzun ve kesintisiz koşul, uyarı kutusundan taşabiliyordu | Metin gerekirse kelime içinden bölünür |
| Bağlantı uyarısı her yoklamada yeniden okunuyordu | Yalnızca başlık canlı bölgedir |
| Azaltılmış harekette dönen simge ve geçişler sürüyordu | Genel kural hepsini durdurur; bekleme her zaman yazıyla da söylenir |
| "Yükleniyor" yazısı pencerenin kenarına yapışıktı | Sayfanın içerik hizasına alındı |
| Süren işlem yazıları, alan adları, `theme-color`, `touch-action` | Kurallara uyduruldu |
| Kullanılmayan alanlar: ayrıntıda `created_at`, `launched_at`, `finished_at`; meta'da `model` | Şemadan, sahte API'den ve spec §8'den silindi. Veritabanı sütunları kalır |

### Bilerek bırakılanlar

- **"İçeriğe geç" bağlantısı yok:** İçerikten önce tek bağlantı vardır.
- **Çubukların genişliği geçişle değişir:** Oran ancak genişlikle doğru görünür; değişim küçüktür, en çok saniyede birdir.
- **Kartların odak çerçevesi yok:** Kart etkileşimli değildir, adım değişince yalnızca programla odaklanır.
- **Ana sayfada gönderilmemiş istek için uyarı yok:** Kısa bir metindir; onay penceresi sık yapılan bir harekette engel olurdu.
- **Açık adım adreste yazmaz:** Hangi adımın açılabileceği kampanyanın durumundan çıkar (D50).
- **Uzun listede sanallaştırma yok:** 200 kampanyalık listede yalnızca taşma ölçüldü, kaydırma hızı ölçülmedi.

### Denenemeyenler

Gerçek telefon, Firefox, Safari ve gerçek ekran okuyucu denenmedi. Ölçümler container'daki Chromium'dadır; %200 yakınlaştırma, yazı boyutu iki katına çıkarılarak denendi.
